import 'dart:convert';
import 'dart:io';

class ApiException implements Exception {
  ApiException(this.message, {this.unauthorized = false});

  final String message;
  final bool unauthorized;

  @override
  String toString() => message;
}

class ApiClient {
  ApiClient({required this.baseUrl, required this.trustSelfSigned});

  final String baseUrl;
  final bool trustSelfSigned;
  String? token;

  late final HttpClient _http = HttpClient()
    ..connectionTimeout = const Duration(seconds: 12)
    ..badCertificateCallback = (cert, host, port) => trustSelfSigned;

  Uri _uri(String path, [Map<String, dynamic>? query]) {
    final root = baseUrl.endsWith('/') ? baseUrl.substring(0, baseUrl.length - 1) : baseUrl;
    final params = <String, String>{};
    query?.forEach((key, value) {
      if (value != null && '$value'.isNotEmpty) params[key] = '$value';
    });
    return Uri.parse('$root$path').replace(queryParameters: params.isEmpty ? null : params);
  }

  Future<dynamic> get(String path, {Map<String, dynamic>? query, Duration? timeout}) {
    return _send('GET', path, query: query, timeout: timeout);
  }

  Future<dynamic> post(String path, {Object? body, Duration? timeout}) {
    return _send('POST', path, body: body, timeout: timeout);
  }

  Future<dynamic> put(String path, {Object? body}) {
    return _send('PUT', path, body: body);
  }

  Future<dynamic> delete(String path, {Object? body}) {
    return _send('DELETE', path, body: body);
  }

  Future<dynamic> _send(
    String method,
    String path, {
    Map<String, dynamic>? query,
    Object? body,
    Duration? timeout,
  }) async {
    final request = await _http.openUrl(method, _uri(path, query));
    request.headers.set(HttpHeaders.acceptHeader, 'application/json');
    final current = token;
    if (current != null && current.isNotEmpty) {
      request.headers.set(HttpHeaders.authorizationHeader, 'Bearer $current');
    }
    if (body != null) {
      request.headers.contentType = ContentType.json;
      request.write(jsonEncode(body));
    }
    final response = await request.close().timeout(timeout ?? const Duration(seconds: 20));
    final text = await response.transform(utf8.decoder).join();
    if (response.statusCode == 401) {
      throw ApiException('登录已失效，请重新登录', unauthorized: true);
    }
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw ApiException('请求失败（${response.statusCode}）');
    }
    final decoded = text.isEmpty ? <String, dynamic>{} : jsonDecode(text);
    if (decoded is! Map) throw ApiException('控制面返回了无法识别的数据');
    final code = decoded['code'];
    if (code != 0) {
      throw ApiException(asMessage(decoded['msg']));
    }
    return decoded['data'];
  }

  String asMessage(dynamic value) {
    final text = value == null ? '' : '$value';
    return text.isEmpty ? '请求失败' : text;
  }

  void close() => _http.close(force: true);
}
