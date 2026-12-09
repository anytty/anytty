// This is a generated file - do not edit.
//
// Generated from cloud/v1/assist.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

import 'assist.pb.dart' as $2;
import 'assist.pbjson.dart';

export 'assist.pb.dart';

abstract class AssistDirectoryServiceBase extends $pb.GeneratedService {
  $async.Future<$2.RegisterAssistCodeResponse> registerAssistCode(
      $pb.ServerContext ctx, $2.RegisterAssistCodeRequest request);
  $async.Future<$2.CancelAssistCodeResponse> cancelAssistCode(
      $pb.ServerContext ctx, $2.CancelAssistCodeRequest request);
  $async.Future<$2.ResolveAssistCodeResponse> resolveAssistCode(
      $pb.ServerContext ctx, $2.ResolveAssistCodeRequest request);

  $pb.GeneratedMessage createRequest($core.String methodName) {
    switch (methodName) {
      case 'RegisterAssistCode':
        return $2.RegisterAssistCodeRequest();
      case 'CancelAssistCode':
        return $2.CancelAssistCodeRequest();
      case 'ResolveAssistCode':
        return $2.ResolveAssistCodeRequest();
      default:
        throw $core.ArgumentError('Unknown method: $methodName');
    }
  }

  $async.Future<$pb.GeneratedMessage> handleCall($pb.ServerContext ctx,
      $core.String methodName, $pb.GeneratedMessage request) {
    switch (methodName) {
      case 'RegisterAssistCode':
        return registerAssistCode(ctx, request as $2.RegisterAssistCodeRequest);
      case 'CancelAssistCode':
        return cancelAssistCode(ctx, request as $2.CancelAssistCodeRequest);
      case 'ResolveAssistCode':
        return resolveAssistCode(ctx, request as $2.ResolveAssistCodeRequest);
      default:
        throw $core.ArgumentError('Unknown method: $methodName');
    }
  }

  $core.Map<$core.String, $core.dynamic> get $json =>
      AssistDirectoryServiceBase$json;
  $core.Map<$core.String, $core.Map<$core.String, $core.dynamic>>
      get $messageJson => AssistDirectoryServiceBase$messageJson;
}
