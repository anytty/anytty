package netpath

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net/netip"
)

const (
	// STUNTransactionIDSize is the 96-bit RFC 5389 transaction ID length.
	STUNTransactionIDSize = 12

	stunHeaderSize        = 20
	stunMagicCookie       = 0x2112A442
	stunTypeBindRequest   = 0x0001
	stunTypeBindSuccess   = 0x0101
	stunAttrMappedAddr    = 0x0001
	stunAttrXORMappedAddr = 0x0020
	stunFamilyIPv4        = 0x01
	stunFamilyIPv6        = 0x02
)

// BuildSTUNBindingRequest constructs a 20-byte RFC 5389 STUN Binding Request
// with a fresh cryptographically random 12-byte transaction ID.
func BuildSTUNBindingRequest() (raw []byte, txID [STUNTransactionIDSize]byte, err error) {
	if _, err = rand.Read(txID[:]); err != nil {
		return nil, [STUNTransactionIDSize]byte{}, err
	}
	raw = make([]byte, stunHeaderSize)
	binary.BigEndian.PutUint16(raw[0:2], stunTypeBindRequest)
	binary.BigEndian.PutUint16(raw[2:4], 0)
	binary.BigEndian.PutUint32(raw[4:8], stunMagicCookie)
	copy(raw[8:20], txID[:])
	return raw, txID, nil
}

// ParseSTUNBindingRequest validates an RFC 5389 STUN Binding Request and
// returns its 12-byte transaction ID.
func ParseSTUNBindingRequest(raw []byte) (txID [STUNTransactionIDSize]byte, ok bool) {
	if len(raw) < stunHeaderSize {
		return txID, false
	}
	if binary.BigEndian.Uint16(raw[0:2]) != stunTypeBindRequest {
		return txID, false
	}
	msgLen := int(binary.BigEndian.Uint16(raw[2:4]))
	if msgLen%4 != 0 || stunHeaderSize+msgLen > len(raw) {
		return txID, false
	}
	if binary.BigEndian.Uint32(raw[4:8]) != stunMagicCookie {
		return txID, false
	}
	copy(txID[:], raw[8:20])
	return txID, true
}

// BuildSTUNBindingSuccess constructs an RFC 5389 STUN Binding Success Response.
// When mapped.IsValid() is true, an XOR-MAPPED-ADDRESS attribute is included;
// otherwise a bare 20-byte Binding Success header is returned.
func BuildSTUNBindingSuccess(txID [STUNTransactionIDSize]byte, mapped netip.AddrPort) ([]byte, error) {
	if !mapped.IsValid() {
		raw := make([]byte, stunHeaderSize)
		binary.BigEndian.PutUint16(raw[0:2], stunTypeBindSuccess)
		binary.BigEndian.PutUint16(raw[2:4], 0)
		binary.BigEndian.PutUint32(raw[4:8], stunMagicCookie)
		copy(raw[8:20], txID[:])
		return raw, nil
	}
	addr := mapped.Addr().Unmap()
	if !addr.IsValid() {
		return nil, errors.New("netpath/stun: invalid mapped IP")
	}

	var attrVal []byte
	if addr.Is4() {
		ip4 := addr.As4()
		attrVal = make([]byte, 8)
		attrVal[1] = stunFamilyIPv4
		binary.BigEndian.PutUint16(attrVal[2:4], mapped.Port()^uint16(stunMagicCookie>>16))
		var cookie [4]byte
		binary.BigEndian.PutUint32(cookie[:], stunMagicCookie)
		for i := range 4 {
			attrVal[4+i] = ip4[i] ^ cookie[i]
		}
	} else {
		ip16 := addr.As16()
		attrVal = make([]byte, 20)
		attrVal[1] = stunFamilyIPv6
		binary.BigEndian.PutUint16(attrVal[2:4], mapped.Port()^uint16(stunMagicCookie>>16))
		var mask [16]byte
		binary.BigEndian.PutUint32(mask[0:4], stunMagicCookie)
		copy(mask[4:16], txID[:])
		for i := range 16 {
			attrVal[4+i] = ip16[i] ^ mask[i]
		}
	}

	attrLen := 4 + len(attrVal)
	raw := make([]byte, stunHeaderSize+attrLen)
	binary.BigEndian.PutUint16(raw[0:2], stunTypeBindSuccess)
	binary.BigEndian.PutUint16(raw[2:4], uint16(attrLen))
	binary.BigEndian.PutUint32(raw[4:8], stunMagicCookie)
	copy(raw[8:20], txID[:])
	binary.BigEndian.PutUint16(raw[20:22], stunAttrXORMappedAddr)
	binary.BigEndian.PutUint16(raw[22:24], uint16(len(attrVal)))
	copy(raw[24:], attrVal)
	return raw, nil
}

// ParseSTUNBindingSuccess parses an RFC 5389 STUN Binding Success Response,
// returning its transaction ID and XOR-MAPPED-ADDRESS (or MAPPED-ADDRESS
// fallback).
func ParseSTUNBindingSuccess(raw []byte) (txID [STUNTransactionIDSize]byte, mapped netip.AddrPort, ok bool) {
	if len(raw) < stunHeaderSize {
		return txID, netip.AddrPort{}, false
	}
	if binary.BigEndian.Uint16(raw[0:2]) != stunTypeBindSuccess {
		return txID, netip.AddrPort{}, false
	}
	msgLen := int(binary.BigEndian.Uint16(raw[2:4]))
	if msgLen%4 != 0 || stunHeaderSize+msgLen > len(raw) {
		return txID, netip.AddrPort{}, false
	}
	if binary.BigEndian.Uint32(raw[4:8]) != stunMagicCookie {
		return txID, netip.AddrPort{}, false
	}
	copy(txID[:], raw[8:20])

	var xorAddr, plainAddr netip.AddrPort
	end := stunHeaderSize + msgLen
	for off := stunHeaderSize; off+4 <= end; {
		attrType := binary.BigEndian.Uint16(raw[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(raw[off+2 : off+4]))
		off += 4
		if off+attrLen > end {
			return txID, netip.AddrPort{}, false
		}
		val := raw[off : off+attrLen]
		switch attrType {
		case stunAttrXORMappedAddr:
			if ap, valid := decodeSTUNAddress(val, true, txID); valid {
				xorAddr = ap
			}
		case stunAttrMappedAddr:
			if ap, valid := decodeSTUNAddress(val, false, txID); valid {
				plainAddr = ap
			}
		}
		pad := (4 - (attrLen % 4)) % 4
		off += attrLen + pad
	}
	if xorAddr.IsValid() {
		return txID, xorAddr, true
	}
	if plainAddr.IsValid() {
		return txID, plainAddr, true
	}
	return txID, netip.AddrPort{}, false
}

func decodeSTUNAddress(val []byte, xor bool, txID [STUNTransactionIDSize]byte) (netip.AddrPort, bool) {
	if len(val) < 4 {
		return netip.AddrPort{}, false
	}
	family := val[1]
	port := binary.BigEndian.Uint16(val[2:4])
	if xor {
		port ^= uint16(stunMagicCookie >> 16)
	}
	if port == 0 {
		return netip.AddrPort{}, false
	}
	switch family {
	case stunFamilyIPv4:
		if len(val) != 8 {
			return netip.AddrPort{}, false
		}
		var ip4 [4]byte
		copy(ip4[:], val[4:8])
		if xor {
			var cookie [4]byte
			binary.BigEndian.PutUint32(cookie[:], stunMagicCookie)
			for i := range 4 {
				ip4[i] ^= cookie[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom4(ip4), port), true
	case stunFamilyIPv6:
		if len(val) != 20 {
			return netip.AddrPort{}, false
		}
		var ip16 [16]byte
		copy(ip16[:], val[4:20])
		if xor {
			var mask [16]byte
			binary.BigEndian.PutUint32(mask[0:4], stunMagicCookie)
			copy(mask[4:16], txID[:])
			for i := range 16 {
				ip16[i] ^= mask[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom16(ip16).Unmap(), port), true
	default:
		return netip.AddrPort{}, false
	}
}
