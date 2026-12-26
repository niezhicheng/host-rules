int asInt(dynamic value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return int.tryParse('$value') ?? fallback;
}

String asString(dynamic value, [String fallback = '']) {
  if (value == null) return fallback;
  return '$value';
}

bool asBool(dynamic value) => value == true;

List<int> asIntList(dynamic value) {
  if (value is! List) return const [];
  return value.map(asInt).toList();
}

class PageResult<T> {
  PageResult({required this.list, required this.total});

  final List<T> list;
  final int total;

  factory PageResult.fromJson(dynamic json, T Function(Map<String, dynamic>) parse) {
    final map = json is Map<String, dynamic> ? json : <String, dynamic>{};
    final raw = map['list'];
    return PageResult(
      list: raw is List
          ? raw.whereType<Map>().map((item) => parse(Map<String, dynamic>.from(item))).toList()
          : <T>[],
      total: asInt(map['total']),
    );
  }
}

class ProjectGroup {
  ProjectGroup({required this.id, required this.name});

  final int id;
  final String name;

  factory ProjectGroup.fromJson(Map<String, dynamic> json) {
    return ProjectGroup(id: asInt(json['ID']), name: asString(json['name']));
  }
}

class AuditPolicy {
  AuditPolicy({
    required this.enabled,
    required this.failure,
    required this.backlogLimit,
    required this.lost,
    required this.rules,
  });

  final String enabled;
  final String failure;
  final String backlogLimit;
  final String lost;
  final List<String> rules;

  factory AuditPolicy.fromJson(dynamic json) {
    final map = json is Map ? Map<String, dynamic>.from(json) : <String, dynamic>{};
    final rules = map['rules'];
    return AuditPolicy(
      enabled: asString(map['enabled']),
      failure: asString(map['failure']),
      backlogLimit: asString(map['backlogLimit']),
      lost: asString(map['lost']),
      rules: rules is List ? rules.map(asString).toList() : const [],
    );
  }
}

class Host {
  Host({
    required this.id,
    required this.agentId,
    required this.projectGroupId,
    required this.platform,
    required this.securityGroupIds,
    required this.hostname,
    required this.telemetryStatus,
    required this.auditStatus,
    required this.audit,
    required this.lastSeen,
  });

  final int id;
  final String agentId;
  final int projectGroupId;
  final String platform;
  final List<int> securityGroupIds;
  final String hostname;
  final String telemetryStatus;
  final String auditStatus;
  final AuditPolicy audit;
  final DateTime? lastSeen;

  bool get online {
    final seen = lastSeen;
    if (seen == null) return false;
    return DateTime.now().difference(seen) < const Duration(seconds: 120);
  }

  String get onlineLabel {
    if (lastSeen == null) return '未连接';
    return online ? '在线' : '离线';
  }

  factory Host.fromJson(Map<String, dynamic> json) {
    final seen = asString(json['lastSeen']);
    return Host(
      id: asInt(json['ID']),
      agentId: asString(json['agentId']),
      projectGroupId: asInt(json['projectGroupId']),
      platform: asString(json['platform']),
      securityGroupIds: asIntList(json['securityGroupIds']),
      hostname: asString(json['hostname']),
      telemetryStatus: asString(json['telemetryStatus']),
      auditStatus: asString(json['auditStatus']),
      audit: AuditPolicy.fromJson(json['audit']),
      lastSeen: seen.isEmpty ? null : DateTime.tryParse(seen)?.toLocal(),
    );
  }
}

class SecurityGroup {
  SecurityGroup({
    required this.id,
    required this.name,
    required this.description,
    required this.isDefault,
    required this.ingressRules,
    required this.egressRules,
    required this.hosts,
  });

  final int id;
  final String name;
  final String description;
  final bool isDefault;
  final int ingressRules;
  final int egressRules;
  final int hosts;

  factory SecurityGroup.fromJson(Map<String, dynamic> json) {
    return SecurityGroup(
      id: asInt(json['ID']),
      name: asString(json['name']),
      description: asString(json['description']),
      isDefault: asBool(json['isDefault']),
      ingressRules: asInt(json['ingressRules']),
      egressRules: asInt(json['egressRules']),
      hosts: asInt(json['hosts']),
    );
  }
}

class Rule {
  Rule({
    required this.id,
    required this.direction,
    required this.action,
    required this.priority,
    required this.protocol,
    required this.portFrom,
    required this.portTo,
    required this.cidr,
    required this.description,
    this.securityGroupId = 0,
    this.hostId = 0,
    this.source = '',
    this.securityGroupName = '',
  });

  final int id;
  final String direction;
  final String action;
  final int priority;
  final String protocol;
  final int portFrom;
  final int portTo;
  final String cidr;
  final String description;
  final int securityGroupId;
  final int hostId;
  final String source;
  final String securityGroupName;

  String get portLabel {
    if (protocol == 'all' || protocol == 'icmp') return '全部';
    if (portFrom == portTo) return '$portFrom';
    return '$portFrom-$portTo';
  }

  factory Rule.fromJson(Map<String, dynamic> json) {
    return Rule(
      id: asInt(json['ID']),
      direction: asString(json['direction']),
      action: asString(json['action']),
      priority: asInt(json['priority'], 100),
      protocol: asString(json['protocol'], 'tcp'),
      portFrom: asInt(json['portFrom']),
      portTo: asInt(json['portTo']),
      cidr: asString(json['cidr']),
      description: asString(json['description']),
      securityGroupId: asInt(json['securityGroupId']),
      hostId: asInt(json['hostId']),
      source: asString(json['source']),
      securityGroupName: asString(json['securityGroupName']),
    );
  }

  Map<String, dynamic> toInput({int? groupId, int? host}) {
    return {
      'securityGroupId': ?groupId,
      'hostId': ?host,
      'direction': direction,
      'action': action,
      'priority': priority,
      'protocol': protocol,
      'portFrom': portFrom,
      'portTo': portTo,
      'cidr': cidr,
      'description': description,
    };
  }
}

class EffectiveRules {
  EffectiveRules({required this.filtering, required this.rules, required this.revision});

  final bool filtering;
  final List<Rule> rules;
  final int revision;

  factory EffectiveRules.fromJson(dynamic json) {
    final map = json is Map ? Map<String, dynamic>.from(json) : <String, dynamic>{};
    final raw = map['rules'];
    return EffectiveRules(
      filtering: asBool(map['filtering']),
      revision: asInt(map['revision']),
      rules: raw is List
          ? raw.whereType<Map>().map((item) => Rule.fromJson(Map<String, dynamic>.from(item))).toList()
          : const [],
    );
  }
}

class Protection {
  Protection({
    required this.enabled,
    required this.synSource,
    required this.synTotal,
    required this.udpSource,
    required this.udpTotal,
    required this.icmpSource,
    required this.icmpTotal,
    required this.scanTargets,
  });

  bool enabled;
  int synSource;
  int synTotal;
  int udpSource;
  int udpTotal;
  int icmpSource;
  int icmpTotal;
  int scanTargets;

  factory Protection.fromJson(dynamic json) {
    final map = json is Map ? Map<String, dynamic>.from(json) : <String, dynamic>{};
    return Protection(
      enabled: asBool(map['enabled']),
      synSource: asInt(map['synSource']),
      synTotal: asInt(map['synTotal']),
      udpSource: asInt(map['udpSource']),
      udpTotal: asInt(map['udpTotal']),
      icmpSource: asInt(map['icmpSource']),
      icmpTotal: asInt(map['icmpTotal']),
      scanTargets: asInt(map['scanTargets']),
    );
  }

  Map<String, dynamic> toJson(int hostId) => {
        'hostId': hostId,
        'enabled': enabled,
        'synSource': synSource,
        'synTotal': synTotal,
        'udpSource': udpSource,
        'udpTotal': udpTotal,
        'icmpSource': icmpSource,
        'icmpTotal': icmpTotal,
        'scanTargets': scanTargets,
      };
}

class HostFlow {
  HostFlow({
    required this.id,
    required this.agentId,
    required this.time,
    required this.direction,
    required this.protocol,
    required this.localAddress,
    required this.localPort,
    required this.remoteAddress,
    required this.remotePort,
  });

  final int id;
  final String agentId;
  final String time;
  final String direction;
  final String protocol;
  final String localAddress;
  final int localPort;
  final String remoteAddress;
  final int remotePort;

  factory HostFlow.fromJson(Map<String, dynamic> json) {
    return HostFlow(
      id: asInt(json['ID']),
      agentId: asString(json['agentId']),
      time: asString(json['time']),
      direction: asString(json['direction']),
      protocol: asString(json['protocol']),
      localAddress: asString(json['localAddress']),
      localPort: asInt(json['localPort']),
      remoteAddress: asString(json['remoteAddress']),
      remotePort: asInt(json['remotePort']),
    );
  }
}

class AuditEvent {
  AuditEvent({
    required this.id,
    required this.time,
    required this.type,
    required this.result,
    required this.account,
    required this.address,
    required this.summary,
  });

  final int id;
  final String time;
  final String type;
  final String result;
  final String account;
  final String address;
  final String summary;

  factory AuditEvent.fromJson(Map<String, dynamic> json) {
    return AuditEvent(
      id: asInt(json['ID']),
      time: asString(json['time']),
      type: asString(json['type']),
      result: asString(json['result']),
      account: asString(json['account']),
      address: asString(json['address']),
      summary: asString(json['summary']),
    );
  }
}

class Topology {
  Topology({
    required this.hosts,
    required this.online,
    required this.inbound,
    required this.outbound,
    required this.nodes,
    required this.links,
  });

  final int hosts;
  final int online;
  final int inbound;
  final int outbound;
  final List<Map<String, dynamic>> nodes;
  final List<Map<String, dynamic>> links;

  factory Topology.fromJson(dynamic json) {
    final map = json is Map ? Map<String, dynamic>.from(json) : <String, dynamic>{};
    final summary = map['summary'] is Map ? Map<String, dynamic>.from(map['summary'] as Map) : <String, dynamic>{};
    List<Map<String, dynamic>> rows(dynamic value) {
      if (value is! List) return const [];
      return value.whereType<Map>().map((item) => Map<String, dynamic>.from(item)).toList();
    }

    return Topology(
      hosts: asInt(summary['hosts']),
      online: asInt(summary['online']),
      inbound: asInt(summary['inbound']),
      outbound: asInt(summary['outbound']),
      nodes: rows(map['nodes']),
      links: rows(map['links']),
    );
  }
}

class DatabaseSettings {
  DatabaseSettings({required this.dbType, required this.summary});

  final String dbType;
  final String summary;

  factory DatabaseSettings.fromJson(dynamic json) {
    final map = json is Map ? Map<String, dynamic>.from(json) : <String, dynamic>{};
    final type = asString(map['dbType'], 'sqlite');
    final endpoint = map[type] is Map ? Map<String, dynamic>.from(map[type] as Map) : <String, dynamic>{};
    final path = asString(endpoint['path']);
    final name = asString(endpoint['dbName']);
    return DatabaseSettings(
      dbType: type,
      summary: [if (path.isNotEmpty) path, if (name.isNotEmpty) name].join(' / '),
    );
  }
}
