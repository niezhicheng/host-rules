class AuditCategory {
  const AuditCategory(this.id, this.name, this.types, [this.prefixes = const []]);

  final String id;
  final String name;
  final List<String> types;
  final List<String> prefixes;
}

const auditCategories = [
  AuditCategory('login', '登录认证', [
    'USER_LOGIN', 'USER_LOGOUT', 'USER_AUTH', 'USER_ACCT', 'USER_START', 'USER_END',
    'LOGIN', 'USER_CMD', 'USER_TTY', 'USER_ROLE_CHANGE', 'USER_ERR',
  ]),
  AuditCategory('cred', '凭据', ['CRED_ACQ', 'CRED_REFR', 'CRED_DISP', 'USER_CHAUTHTOK']),
  AuditCategory('account', '账号管理', [
    'USER_MGMT', 'GRP_MGMT', 'ADD_USER', 'DEL_USER', 'ADD_GROUP', 'DEL_GROUP', 'ACCT_LOCK', 'ACCT_UNLOCK',
  ]),
  AuditCategory('access', '访问控制', [
    'AVC', 'USER_AVC', 'SELINUX_ERR', 'USER_SELINUX_ERR', 'MAC_POLICY_LOAD', 'MAC_STATUS',
  ]),
  AuditCategory('syscall', '系统调用', [
    'SYSCALL', 'PATH', 'CWD', 'EXECVE', 'SOCKADDR', 'FD_PAIR', 'BPRM_FCAPS', 'MMAP',
  ]),
  AuditCategory('network', '网络', ['NETFILTER_CFG', 'ANOM_PROMISCUOUS', 'BPF', 'NETFILTER_PKT']),
  AuditCategory('crypto', '加密', [
    'CRYPTO_KEY_USER', 'CRYPTO_SESSION', 'CRYPTO_FAILURE_USER', 'CRYPTO_REPLAY_USER',
  ], ['CRYPTO_']),
  AuditCategory('service', '服务', ['SERVICE_START', 'SERVICE_STOP']),
  AuditCategory('audit', '审计服务', [
    'DAEMON_START', 'DAEMON_END', 'DAEMON_ABORT', 'DAEMON_CONFIG', 'DAEMON_RECONFIG',
    'DAEMON_ROTATE', 'DAEMON_RESUME', 'CONFIG_CHANGE', 'FEATURE_CHANGE', 'TIME_ADJNTPVAL',
  ], ['DAEMON_']),
  AuditCategory('anomaly', '异常', [
    'ANOM_ABEND', 'ANOM_LOGIN_FAILURES', 'ANOM_ACCESS_FS', 'ANOM_EXEC', 'ANOM_MK_EXEC',
  ], ['ANOM_']),
  AuditCategory('integrity', '完整性', [
    'INTEGRITY_DATA', 'INTEGRITY_METADATA', 'INTEGRITY_STATUS', 'INTEGRITY_HASH', 'INTEGRITY_RULE',
  ], ['INTEGRITY_']),
  AuditCategory('other', '其他', []),
];

String auditCategoryOf(String type) {
  for (final item in auditCategories) {
    if (item.types.contains(type)) return item.id;
    if (item.prefixes.any(type.startsWith)) return item.id;
  }
  return 'other';
}

String auditCategoryName(String type) {
  final id = auditCategoryOf(type);
  return auditCategories.firstWhere((item) => item.id == id).name;
}

String auditStatusLabel(String status) {
  if (status == 'missing') return '请安装auditd';
  if (status == 'stopped') return '未启动';
  if (status == 'running') return '已启用';
  return status.isEmpty ? '未上报' : status;
}

String auditEnabledLabel(String enabled) {
  if (enabled == '1' || enabled == 'yes' || enabled == 'true') return '开启';
  if (enabled == '0' || enabled == 'no' || enabled == 'false') return '关闭';
  if (enabled == '2') return '锁定';
  return enabled.isEmpty ? '未上报' : enabled;
}
