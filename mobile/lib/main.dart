import 'package:flutter/material.dart';

import 'session.dart';
import 'ui/flows_page.dart';
import 'ui/hosts_page.dart';
import 'ui/login_page.dart';
import 'ui/more_page.dart';
import 'ui/security_pages.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final session = Session();
  await session.restore();
  runApp(HostRulesApp(session: session));
}

class HostRulesApp extends StatelessWidget {
  const HostRulesApp({super.key, required this.session});

  final Session session;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: session,
      builder: (context, _) {
        return MaterialApp(
          title: '主机规则',
          debugShowCheckedModeBanner: false,
          theme: ThemeData(
            colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF2F6FED)),
            useMaterial3: true,
          ),
          home: !session.ready
              ? const Scaffold(body: Center(child: CircularProgressIndicator()))
              : session.loggedIn
                  ? HomeShell(session: session)
                  : LoginPage(session: session),
        );
      },
    );
  }
}

class HomeShell extends StatefulWidget {
  const HomeShell({super.key, required this.session});

  final Session session;

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  int index = 0;

  @override
  Widget build(BuildContext context) {
    final pages = [
      HostsPage(session: widget.session),
      SecurityGroupsPage(session: widget.session),
      FlowsPage(session: widget.session),
      MorePage(session: widget.session),
    ];
    return Scaffold(
      body: pages[index],
      bottomNavigationBar: NavigationBar(
        selectedIndex: index,
        onDestinationSelected: (value) => setState(() => index = value),
        destinations: const [
          NavigationDestination(icon: Icon(Icons.dns_outlined), label: '主机'),
          NavigationDestination(icon: Icon(Icons.shield_outlined), label: '安全组'),
          NavigationDestination(icon: Icon(Icons.route_outlined), label: '连接'),
          NavigationDestination(icon: Icon(Icons.more_horiz), label: '更多'),
        ],
      ),
    );
  }
}
