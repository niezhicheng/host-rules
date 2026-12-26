import 'package:flutter_test/flutter_test.dart';
import 'package:host_rules_mobile/audit.dart';
import 'package:host_rules_mobile/api/models.dart';
import 'package:host_rules_mobile/main.dart';
import 'package:host_rules_mobile/session.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('audit events use the same categories as the console', () {
    expect(auditCategoryOf('USER_LOGIN'), 'login');
    expect(auditCategoryOf('CRYPTO_KEY_USER'), 'crypto');
    expect(auditCategoryOf('NETFILTER_CFG'), 'network');
    expect(auditCategoryName('SOMETHING_ELSE'), '其他');
    expect(auditEnabledLabel('1'), '开启');
    expect(auditEnabledLabel('0'), '关闭');
  });

  test('host online window matches the console', () {
    final host = Host.fromJson({
      'ID': 1,
      'agentId': 'lab',
      'projectGroupId': 0,
      'platform': 'linux',
      'securityGroupIds': [1],
      'lastSeen': DateTime.now().toUtc().toIso8601String(),
    });
    expect(host.online, isTrue);
    expect(host.securityGroupIds, [1]);
  });

  testWidgets('login page asks for the control plane', (tester) async {
    SharedPreferences.setMockInitialValues({});
    final session = Session()..ready = true;
    await tester.pumpWidget(HostRulesApp(session: session));
    expect(find.text('主机规则'), findsOneWidget);
    expect(find.text('登录'), findsOneWidget);
  });
}
