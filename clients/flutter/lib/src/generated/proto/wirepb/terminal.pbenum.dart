// This is a generated file - do not edit.
//
// Generated from wirepb/terminal.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// ResponseEncoding 描述 ResponseEnvelope.result 的传输编码。
class ResponseEncoding extends $pb.ProtobufEnum {
  static const ResponseEncoding RESPONSE_ENCODING_RAW =
      ResponseEncoding._(0, _omitEnumNames ? '' : 'RESPONSE_ENCODING_RAW');
  static const ResponseEncoding RESPONSE_ENCODING_DEFLATE =
      ResponseEncoding._(1, _omitEnumNames ? '' : 'RESPONSE_ENCODING_DEFLATE');

  /// RESPONSE_ENCODING_ZSTD 是 zstd(SpeedFastest)：比 deflate 小约 1.5×，
  /// 服务端 CPU 低一个数量级。客户端必须在 Hello 里声明 screen.zstd.v1。
  static const ResponseEncoding RESPONSE_ENCODING_ZSTD =
      ResponseEncoding._(2, _omitEnumNames ? '' : 'RESPONSE_ENCODING_ZSTD');

  static const $core.List<ResponseEncoding> values = <ResponseEncoding>[
    RESPONSE_ENCODING_RAW,
    RESPONSE_ENCODING_DEFLATE,
    RESPONSE_ENCODING_ZSTD,
  ];

  static final $core.List<ResponseEncoding?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static ResponseEncoding? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ResponseEncoding._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
