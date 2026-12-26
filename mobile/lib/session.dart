import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api/client.dart';

class Session extends ChangeNotifier {
  String baseUrl = '';
  bool trustSelfSigned = true;
  String? token;
  ApiClient? api;
  bool ready = false;

  bool get loggedIn => token != null && token!.isNotEmpty && api != null;

  Future<void> restore() async {
    final prefs = await SharedPreferences.getInstance();
    baseUrl = prefs.getString('baseUrl') ?? '';
    trustSelfSigned = prefs.getBool('trustSelfSigned') ?? true;
    token = prefs.getString('token');
    if (baseUrl.isNotEmpty && token != null && token!.isNotEmpty) {
      api = ApiClient(baseUrl: baseUrl, trustSelfSigned: trustSelfSigned)..token = token;
      try {
        await api!.get('/api/user/getUserInfo');
      } on ApiException catch (error) {
        if (error.unauthorized) await logout();
      } catch (_) {
        // 控制面暂时不可达时保留会话，进入后由页面提示。
      }
    }
    ready = true;
    notifyListeners();
  }

  Future<void> login({
    required String url,
    required String username,
    required String password,
    required bool trust,
  }) async {
    final normalized = url.trim().replaceAll(RegExp(r'/+$'), '');
    if (!normalized.startsWith('http://') && !normalized.startsWith('https://')) {
      throw ApiException('控制面地址须以 http:// 或 https:// 开头');
    }
    final client = ApiClient(baseUrl: normalized, trustSelfSigned: trust);
    final data = await client.post('/api/base/login', body: {
      'username': username.trim(),
      'password': password,
    });
    final next = data is Map ? '${data['token'] ?? ''}' : '';
    if (next.isEmpty) {
      client.close();
      throw ApiException('登录成功但没有返回会话');
    }
    api?.close();
    baseUrl = normalized;
    trustSelfSigned = trust;
    token = next;
    client.token = next;
    api = client;
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('baseUrl', baseUrl);
    await prefs.setBool('trustSelfSigned', trustSelfSigned);
    await prefs.setString('token', next);
    notifyListeners();
  }

  Future<void> logout() async {
    try {
      await api?.post('/api/user/logout');
    } catch (_) {}
    api?.close();
    api = null;
    token = null;
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove('token');
    notifyListeners();
  }

  Future<T> guard<T>(Future<T> Function(ApiClient client) action) async {
    final client = api;
    if (client == null) throw ApiException('尚未登录', unauthorized: true);
    try {
      return await action(client);
    } on ApiException catch (error) {
      if (error.unauthorized) await logout();
      rethrow;
    }
  }
}
