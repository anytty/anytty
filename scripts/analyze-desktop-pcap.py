#!/usr/bin/env python3
"""Summarize an AnyTTY or UU desktop RTP pcap without decrypting SRTP.

The script reads classic libpcap files with DLT_RAW (101), Ethernet (1), or
Linux cooked capture (113). It picks the busiest UDP flow, then reports packet
sizes, interarrival percentiles, burst grouping, and (when the RTP payload is
not encrypted) H.264/H.265 keyframe sizes.
"""

from __future__ import annotations

import argparse
import json
import struct
import sys
from collections import Counter, defaultdict
from dataclasses import dataclass, field
from pathlib import Path


@dataclass
class Packet:
    at: float
    src_port: int
    dst_port: int
    payload: bytes
    rtp_timestamp: int | None = None
    rtp_marker: bool = False
    keyframe: bool = False


def read_pcap(path: Path) -> tuple[int, list[tuple[float, bytes]]]:
    raw = path.read_bytes()
    if len(raw) < 24:
        raise ValueError("pcap is shorter than the global header")
    magic = raw[:4]
    if magic == b"\xd4\xc3\xb2\xa1":
        endian, nano = "<", False
    elif magic == b"\xa1\xb2\xc3\xd4":
        endian, nano = ">", False
    elif magic == b"\x4d\x3c\xb2\xa1":
        endian, nano = "<", True
    elif magic == b"\xa1\xb2\x3c\x4d":
        endian, nano = ">", True
    else:
        raise ValueError(f"unsupported pcap magic {magic.hex()}")
    linktype = struct.unpack(endian + "I", raw[20:24])[0]
    records: list[tuple[float, bytes]] = []
    offset = 24
    while offset + 16 <= len(raw):
        sec, frac, incl_len, _orig_len = struct.unpack(endian + "IIII", raw[offset : offset + 16])
        offset += 16
        data = raw[offset : offset + incl_len]
        offset += incl_len
        if len(data) != incl_len:
            break
        scale = 1_000_000_000 if nano else 1_000_000
        records.append((sec + frac / scale, data))
    return linktype, records


def ipv4_udp(data: bytes, linktype: int) -> tuple[int, int, bytes] | None:
    if linktype == 1:  # Ethernet
        if len(data) < 14:
            return None
        ethertype = struct.unpack("!H", data[12:14])[0]
        offset = 14
        if ethertype == 0x8100 and len(data) >= 18:
            ethertype = struct.unpack("!H", data[16:18])[0]
            offset = 18
        if ethertype != 0x0800:
            return None
    elif linktype == 101:  # Raw IP
        offset = 0
    elif linktype == 113:  # Linux cooked
        if len(data) < 16:
            return None
        offset = 16
    else:
        return None
    if len(data) < offset + 20:
        return None
    version = data[offset] >> 4
    ihl = (data[offset] & 0x0F) * 4
    if version != 4 or ihl < 20 or len(data) < offset + ihl + 8:
        return None
    if data[offset + 9] != 17:
        return None
    fragment = struct.unpack("!H", data[offset + 6 : offset + 8])[0] & 0x1FFF
    if fragment:
        return None
    udp = offset + ihl
    src_port, dst_port, udp_len = struct.unpack("!HHH", data[udp : udp + 6])
    if udp_len < 8:
        return None
    payload = data[udp + 8 : udp + udp_len]
    return src_port, dst_port, payload


def rtp_payload_offset(payload: bytes) -> tuple[int, int, int, bool] | None:
    if len(payload) < 12 or payload[0] >> 6 != 2:
        return None
    sequence, timestamp = struct.unpack("!HI", payload[2:8])
    marker = bool(payload[1] & 0x80)
    csrc = payload[0] & 0x0F
    offset = 12 + csrc * 4
    if payload[0] & 0x10:
        if len(payload) < offset + 4:
            return None
        ext_len = struct.unpack("!H", payload[offset + 2 : offset + 4])[0]
        offset += 4 + ext_len * 4
    if offset > len(payload):
        return None
    return offset, sequence, timestamp, marker


def detect_keyframe(codec: str, data: bytes) -> bool:
    if not data:
        return False
    if codec == "h265":
        nal_type = (data[0] >> 1) & 0x3F
        if 16 <= nal_type <= 21:
            return True
        if nal_type == 49 and len(data) > 2:
            return 16 <= (data[2] & 0x3F) <= 21
        return False
    nal_type = data[0] & 0x1F
    if nal_type == 5:
        return True
    if nal_type == 28 and len(data) > 1:
        return (data[1] & 0x1F) == 5
    if nal_type == 24 and len(data) > 3:
        return (data[3] & 0x1F) == 5
    return False


def max_bytes_in_windows(packets: list[Packet]) -> dict:
    result = {}
    for window_ms in (2, 5, 10, 20):
        best_bytes = 0
        best_packets = 0
        left = 0
        current_bytes = 0
        for right, packet in enumerate(packets):
            current_bytes += len(packet.payload)
            while (packet.at - packets[left].at) * 1000 > window_ms:
                current_bytes -= len(packets[left].payload)
                left += 1
            if current_bytes > best_bytes:
                best_bytes = current_bytes
            best_packets = max(best_packets, right - left + 1)
        result[f"{window_ms}ms"] = {
            "max_bytes": best_bytes,
            "max_kb": round(best_bytes / 1024, 1),
            "max_packets": best_packets,
        }
    return result


def percentile(values: list[float], ratio: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    index = min(len(ordered) - 1, int(len(ordered) * ratio))
    return ordered[index]


def analyze(path: Path, codec: str, start_offset: float = 0.0, duration: float = 0.0) -> dict:
    linktype, records = read_pcap(path)
    packets: list[Packet] = []
    for at, data in records:
        flow = ipv4_udp(data, linktype)
        if flow is None:
            continue
        src_port, dst_port, payload = flow
        packet = Packet(at=at, src_port=src_port, dst_port=dst_port, payload=payload)
        rtp = rtp_payload_offset(payload)
        if rtp is not None:
            offset, _sequence, timestamp, marker = rtp
            packet.rtp_timestamp = timestamp
            packet.rtp_marker = marker
            if codec != "none":
                packet.keyframe = detect_keyframe(codec, payload[offset:])
        packets.append(packet)
    if not packets:
        return {"path": str(path), "error": "no UDP packets"}

    by_port = Counter()
    bytes_by_port = Counter()
    for packet in packets:
        by_port[packet.dst_port] += 1
        bytes_by_port[packet.dst_port] += len(packet.payload)
    media_port = max(bytes_by_port, key=bytes_by_port.get)
    media = [p for p in packets if p.dst_port == media_port and p.rtp_timestamp is not None]
    if start_offset > 0 or duration > 0:
        base = media[0].at + start_offset
        end = base + duration if duration > 0 else float("inf")
        media = [packet for packet in media if base <= packet.at < end]
    if not media:
        return {"path": str(path), "error": "no RTP packets in requested window", "ports": by_port.most_common(5)}

    start = media[0].at
    for packet in media:
        packet.at -= start
    gaps = [(media[i].at - media[i - 1].at) * 1000 for i in range(1, len(media))]
    payload_sizes = [len(packet.payload) for packet in media]

    burst_stats = {}
    for threshold_ms in (1.0, 2.0, 5.0, 10.0):
        bursts: list[tuple[float, int, int]] = []
        current_start = media[0].at
        current_bytes = len(media[0].payload)
        current_packets = 1
        for index in range(1, len(media)):
            gap_ms = (media[index].at - media[index - 1].at) * 1000
            if gap_ms <= threshold_ms:
                current_bytes += len(media[index].payload)
                current_packets += 1
            else:
                bursts.append((current_start, current_bytes, current_packets))
                current_start = media[index].at
                current_bytes = len(media[index].payload)
                current_packets = 1
        bursts.append((current_start, current_bytes, current_packets))
        max_burst_bytes = max(size for _, size, _ in bursts)
        burst_stats[f"{threshold_ms:g}ms"] = {
            "bursts": len(bursts),
            "bursts_per_second": round(len(bursts) / max(media[-1].at, 0.001), 1),
            "max_burst_bytes": max_burst_bytes,
            "max_burst_kb": round(max_burst_bytes / 1024, 1),
            "max_burst_packets": max(count for _, _, count in bursts),
        }

    frames: list[dict] = []
    if codec != "none":
        current_timestamp = None
        current_size = 0
        current_packets = 0
        current_key = False
        for packet in media:
            if packet.rtp_timestamp != current_timestamp:
                if current_timestamp is not None:
                    frames.append(
                        {
                            "bytes": current_size,
                            "packets": current_packets,
                            "keyframe": current_key,
                        }
                    )
                current_timestamp = packet.rtp_timestamp
                current_size = 0
                current_packets = 0
                current_key = False
            current_size += len(packet.payload)
            current_packets += 1
            current_key = current_key or packet.keyframe
        if current_timestamp is not None:
            frames.append({"bytes": current_size, "packets": current_packets, "keyframe": current_key})

    keyframes = [frame["bytes"] for frame in frames if frame["keyframe"]]
    return {
        "path": str(path),
        "linktype": linktype,
        "media_port": media_port,
        "duration_s": round(media[-1].at, 3),
        "udp_packets": len(media),
        "udp_bytes": sum(payload_sizes),
        "mbps": round(sum(payload_sizes) * 8 / max(media[-1].at, 0.001) / 1_000_000, 2),
        "packet_payload_min": min(payload_sizes),
        "packet_payload_p50": int(percentile(payload_sizes, 0.50)),
        "packet_payload_p99": int(percentile(payload_sizes, 0.99)),
        "packet_payload_max": max(payload_sizes),
        "interarrival_p50_ms": round(percentile(gaps, 0.50), 3),
        "interarrival_p99_ms": round(percentile(gaps, 0.99), 3),
        "interarrival_max_ms": round(max(gaps) if gaps else 0.0, 3),
        "bursts": burst_stats,
        "windows": max_bytes_in_windows(media),
        "rtp_frames": len(frames),
        "keyframes": keyframes,
        "keyframe_count": len(keyframes),
        "keyframe_max_kb": round(max(keyframes) / 1024, 1) if keyframes else None,
        "keyframe_avg_kb": round(sum(keyframes) / len(keyframes) / 1024, 1) if keyframes else None,
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("pcap", type=Path)
    parser.add_argument("--codec", choices=("auto", "h264", "h265", "none"), default="none")
    parser.add_argument("--start", type=float, default=0.0, help="skip seconds from capture start")
    parser.add_argument("--duration", type=float, default=0.0, help="analyze only this many seconds")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args()
    codec = args.codec
    if codec == "auto":
        # Try both and keep the one that finds more plausible keyframes.
        h264 = analyze(args.pcap, "h264", args.start, args.duration)
        h265 = analyze(args.pcap, "h265", args.start, args.duration)
        codec = "h265" if h265.get("keyframe_count", 0) > h264.get("keyframe_count", 0) else "h264"
    result = analyze(args.pcap, codec, args.start, args.duration)
    if args.json:
        print(json.dumps(result, indent=2))
    else:
        for key, value in result.items():
            print(f"{key}: {value}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
