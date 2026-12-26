import 'package:flutter/material.dart';

import '../session.dart';
import 'widgets.dart';

class LoginPage extends StatefulWidget {
  const LoginPage({super.key, required this.session});

  final Session session;

  @override
  State<LoginPage> createState() => _LoginPageState();
}

class _LoginPageState extends State<LoginPage> {
  late final TextEditingController url;
  final username = TextEditingController(text: 'admin');
  final password = TextEditingController();
  late bool trust;
  bool busy = false;

  @override
  void initState() {
    super.initState();
    url = TextEditingController(text: widget.session.baseUrl);
    trust = widget.session.trustSelfSigned;
  }

  @override
  void dispose() {
    url.dispose();
    username.dispose();
    password.dispose();
    super.dispose();
  }

  Future<void> submit() async {
    setState(() => busy = true);
    try {
      await widget.session.login(
        url: url.text,
        username: username.text,
        password: password.text,
        trust: trust,
      );
    } catch (error) {
      if (mounted) showMessage(context, error);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(20, 36, 20, 24),
          children: [
            const Text('主机规则', style: TextStyle(fontSize: 28, fontWeight: FontWeight.w700)),
            const SizedBox(height: 8),
            const Text('用手机连接控制面，查看主机并管理安全组规则。', style: TextStyle(color: Color(0xFF667085))),
            const SizedBox(height: 28),
            TextField(
              controller: url,
              keyboardType: TextInputType.url,
              decoration: const InputDecoration(
                labelText: '控制面地址',
                hintText: 'https://主机地址:18880',
                border: OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: username,
              decoration: const InputDecoration(labelText: '账号', border: OutlineInputBorder()),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: password,
              obscureText: true,
              decoration: const InputDecoration(labelText: '密码', border: OutlineInputBorder()),
              onSubmitted: (_) => submit(),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('信任该控制面的证书'),
              value: trust,
              onChanged: (value) => setState(() => trust = value),
            ),
            const Text(
              '一键安装生成的是内部证书，手机默认需要打开这项。',
              style: TextStyle(color: Color(0xFF667085)),
            ),
            const SizedBox(height: 8),
            FilledButton(
              onPressed: busy ? null : submit,
              child: Text(busy ? '正在登录' : '登录'),
            ),
          ],
        ),
      ),
    );
  }
}
