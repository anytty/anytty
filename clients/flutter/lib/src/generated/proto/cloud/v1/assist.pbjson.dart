// This is a generated file - do not edit.
//
// Generated from cloud/v1/assist.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports
// ignore_for_file: unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

import 'package:protobuf/well_known_types/google/protobuf/timestamp.pbjson.dart'
    as $0;

import 'enrollment.pbjson.dart' as $1;

@$core.Deprecated('Use registerAssistCodeRequestDescriptor instead')
const RegisterAssistCodeRequest$json = {
  '1': 'RegisterAssistCodeRequest',
  '2': [
    {'1': 'assist_code', '3': 1, '4': 1, '5': 9, '10': 'assistCode'},
    {'1': 'device_id', '3': 2, '4': 1, '5': 9, '10': 'deviceId'},
    {
      '1': 'device_public_key',
      '3': 3,
      '4': 1,
      '5': 12,
      '10': 'devicePublicKey'
    },
    {
      '1': 'expires_at',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.google.protobuf.Timestamp',
      '10': 'expiresAt'
    },
  ],
};

/// Descriptor for `RegisterAssistCodeRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List registerAssistCodeRequestDescriptor = $convert.base64Decode(
    'ChlSZWdpc3RlckFzc2lzdENvZGVSZXF1ZXN0Eh8KC2Fzc2lzdF9jb2RlGAEgASgJUgphc3Npc3'
    'RDb2RlEhsKCWRldmljZV9pZBgCIAEoCVIIZGV2aWNlSWQSKgoRZGV2aWNlX3B1YmxpY19rZXkY'
    'AyABKAxSD2RldmljZVB1YmxpY0tleRI5CgpleHBpcmVzX2F0GAQgASgLMhouZ29vZ2xlLnByb3'
    'RvYnVmLlRpbWVzdGFtcFIJZXhwaXJlc0F0');

@$core.Deprecated('Use registerAssistCodeResponseDescriptor instead')
const RegisterAssistCodeResponse$json = {
  '1': 'RegisterAssistCodeResponse',
  '2': [
    {
      '1': 'edge_locator',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.anytty.cloud.v1.EdgeLocator',
      '10': 'edgeLocator'
    },
  ],
};

/// Descriptor for `RegisterAssistCodeResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List registerAssistCodeResponseDescriptor =
    $convert.base64Decode(
        'ChpSZWdpc3RlckFzc2lzdENvZGVSZXNwb25zZRI/CgxlZGdlX2xvY2F0b3IYASABKAsyHC5hbn'
        'l0dHkuY2xvdWQudjEuRWRnZUxvY2F0b3JSC2VkZ2VMb2NhdG9y');

@$core.Deprecated('Use cancelAssistCodeRequestDescriptor instead')
const CancelAssistCodeRequest$json = {
  '1': 'CancelAssistCodeRequest',
  '2': [
    {'1': 'assist_code', '3': 1, '4': 1, '5': 9, '10': 'assistCode'},
  ],
};

/// Descriptor for `CancelAssistCodeRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelAssistCodeRequestDescriptor =
    $convert.base64Decode(
        'ChdDYW5jZWxBc3Npc3RDb2RlUmVxdWVzdBIfCgthc3Npc3RfY29kZRgBIAEoCVIKYXNzaXN0Q2'
        '9kZQ==');

@$core.Deprecated('Use cancelAssistCodeResponseDescriptor instead')
const CancelAssistCodeResponse$json = {
  '1': 'CancelAssistCodeResponse',
};

/// Descriptor for `CancelAssistCodeResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelAssistCodeResponseDescriptor =
    $convert.base64Decode('ChhDYW5jZWxBc3Npc3RDb2RlUmVzcG9uc2U=');

@$core.Deprecated('Use resolveAssistCodeRequestDescriptor instead')
const ResolveAssistCodeRequest$json = {
  '1': 'ResolveAssistCodeRequest',
  '2': [
    {'1': 'assist_code', '3': 1, '4': 1, '5': 9, '10': 'assistCode'},
  ],
};

/// Descriptor for `ResolveAssistCodeRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resolveAssistCodeRequestDescriptor =
    $convert.base64Decode(
        'ChhSZXNvbHZlQXNzaXN0Q29kZVJlcXVlc3QSHwoLYXNzaXN0X2NvZGUYASABKAlSCmFzc2lzdE'
        'NvZGU=');

@$core.Deprecated('Use resolveAssistCodeResponseDescriptor instead')
const ResolveAssistCodeResponse$json = {
  '1': 'ResolveAssistCodeResponse',
  '2': [
    {'1': 'device_id', '3': 1, '4': 1, '5': 9, '10': 'deviceId'},
    {
      '1': 'device_public_key',
      '3': 2,
      '4': 1,
      '5': 12,
      '10': 'devicePublicKey'
    },
    {
      '1': 'device_fingerprint',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'deviceFingerprint'
    },
    {
      '1': 'edge_locator',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.anytty.cloud.v1.EdgeLocator',
      '10': 'edgeLocator'
    },
    {
      '1': 'expires_at',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.google.protobuf.Timestamp',
      '10': 'expiresAt'
    },
  ],
};

/// Descriptor for `ResolveAssistCodeResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resolveAssistCodeResponseDescriptor = $convert.base64Decode(
    'ChlSZXNvbHZlQXNzaXN0Q29kZVJlc3BvbnNlEhsKCWRldmljZV9pZBgBIAEoCVIIZGV2aWNlSW'
    'QSKgoRZGV2aWNlX3B1YmxpY19rZXkYAiABKAxSD2RldmljZVB1YmxpY0tleRItChJkZXZpY2Vf'
    'ZmluZ2VycHJpbnQYAyABKAlSEWRldmljZUZpbmdlcnByaW50Ej8KDGVkZ2VfbG9jYXRvchgEIA'
    'EoCzIcLmFueXR0eS5jbG91ZC52MS5FZGdlTG9jYXRvclILZWRnZUxvY2F0b3ISOQoKZXhwaXJl'
    'c19hdBgFIAEoCzIaLmdvb2dsZS5wcm90b2J1Zi5UaW1lc3RhbXBSCWV4cGlyZXNBdA==');

const $core.Map<$core.String, $core.dynamic> AssistDirectoryServiceBase$json = {
  '1': 'AssistDirectoryService',
  '2': [
    {
      '1': 'RegisterAssistCode',
      '2': '.anytty.cloud.v1.RegisterAssistCodeRequest',
      '3': '.anytty.cloud.v1.RegisterAssistCodeResponse'
    },
    {
      '1': 'CancelAssistCode',
      '2': '.anytty.cloud.v1.CancelAssistCodeRequest',
      '3': '.anytty.cloud.v1.CancelAssistCodeResponse'
    },
    {
      '1': 'ResolveAssistCode',
      '2': '.anytty.cloud.v1.ResolveAssistCodeRequest',
      '3': '.anytty.cloud.v1.ResolveAssistCodeResponse'
    },
  ],
};

@$core.Deprecated('Use assistDirectoryServiceDescriptor instead')
const $core.Map<$core.String, $core.Map<$core.String, $core.dynamic>>
    AssistDirectoryServiceBase$messageJson = {
  '.anytty.cloud.v1.RegisterAssistCodeRequest': RegisterAssistCodeRequest$json,
  '.google.protobuf.Timestamp': $0.Timestamp$json,
  '.anytty.cloud.v1.RegisterAssistCodeResponse':
      RegisterAssistCodeResponse$json,
  '.anytty.cloud.v1.EdgeLocator': $1.EdgeLocator$json,
  '.anytty.cloud.v1.CancelAssistCodeRequest': CancelAssistCodeRequest$json,
  '.anytty.cloud.v1.CancelAssistCodeResponse': CancelAssistCodeResponse$json,
  '.anytty.cloud.v1.ResolveAssistCodeRequest': ResolveAssistCodeRequest$json,
  '.anytty.cloud.v1.ResolveAssistCodeResponse': ResolveAssistCodeResponse$json,
};

/// Descriptor for `AssistDirectoryService`. Decode as a `google.protobuf.ServiceDescriptorProto`.
final $typed_data.Uint8List assistDirectoryServiceDescriptor = $convert.base64Decode(
    'ChZBc3Npc3REaXJlY3RvcnlTZXJ2aWNlEm0KElJlZ2lzdGVyQXNzaXN0Q29kZRIqLmFueXR0eS'
    '5jbG91ZC52MS5SZWdpc3RlckFzc2lzdENvZGVSZXF1ZXN0GisuYW55dHR5LmNsb3VkLnYxLlJl'
    'Z2lzdGVyQXNzaXN0Q29kZVJlc3BvbnNlEmcKEENhbmNlbEFzc2lzdENvZGUSKC5hbnl0dHkuY2'
    'xvdWQudjEuQ2FuY2VsQXNzaXN0Q29kZVJlcXVlc3QaKS5hbnl0dHkuY2xvdWQudjEuQ2FuY2Vs'
    'QXNzaXN0Q29kZVJlc3BvbnNlEmoKEVJlc29sdmVBc3Npc3RDb2RlEikuYW55dHR5LmNsb3VkLn'
    'YxLlJlc29sdmVBc3Npc3RDb2RlUmVxdWVzdBoqLmFueXR0eS5jbG91ZC52MS5SZXNvbHZlQXNz'
    'aXN0Q29kZVJlc3BvbnNl');
