import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

import 'desktop_control_config.dart';

/// One named control layout + binding recipe.
final class DesktopControlProfile {
  const DesktopControlProfile({
    required this.id,
    required this.name,
    required this.config,
  });

  final String id;
  final String name;
  final DesktopControlConfig config;

  DesktopControlProfile copyWith({
    String? name,
    DesktopControlConfig? config,
  }) => DesktopControlProfile(
    id: id,
    name: name ?? this.name,
    config: config ?? this.config,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'name': name,
    'config': config.toJson(),
  };

  static DesktopControlProfile? fromJson(Object? value) {
    if (value is! Map) return null;
    final id = value['id'];
    final name = value['name'];
    if (id is! String || name is! String) return null;
    final config = DesktopControlConfig.fromJson(value['config']);
    if (config == null) return null;
    return DesktopControlProfile(id: id, name: name, config: config);
  }
}

final class DesktopControlProfileSet {
  const DesktopControlProfileSet({
    required this.profiles,
    required this.activeId,
  });

  final List<DesktopControlProfile> profiles;
  final String activeId;

  DesktopControlProfile get active {
    for (final profile in profiles) {
      if (profile.id == activeId) return profile;
    }
    return profiles.first;
  }

  DesktopControlProfileSet withProfile(DesktopControlProfile profile) {
    final exists = profiles.any((item) => item.id == profile.id);
    return DesktopControlProfileSet(
      profiles: exists
          ? [
              for (final item in profiles)
                item.id == profile.id ? profile : item,
            ]
          : [...profiles, profile],
      activeId: activeId,
    );
  }

  DesktopControlProfileSet remove(String id) {
    if (profiles.length <= 1) return this;
    final next = profiles.where((profile) => profile.id != id).toList();
    return DesktopControlProfileSet(
      profiles: next,
      activeId: activeId == id ? next.first.id : activeId,
    );
  }

  DesktopControlProfileSet activate(String id) {
    if (!profiles.any((profile) => profile.id == id)) return this;
    return DesktopControlProfileSet(profiles: profiles, activeId: id);
  }

  DesktopControlProfileSet rename(String id, String name) =>
      DesktopControlProfileSet(
        profiles: [
          for (final profile in profiles)
            profile.id == id ? profile.copyWith(name: name) : profile,
        ],
        activeId: activeId,
      );

  Map<String, Object?> toJson() => <String, Object?>{
    'version': 1,
    'activeId': activeId,
    'profiles': [for (final profile in profiles) profile.toJson()],
  };

  static DesktopControlProfileSet? fromJson(Object? value) {
    if (value is! Map) return null;
    final raw = value['profiles'];
    if (raw is! List) return null;
    final profiles = raw
        .map(DesktopControlProfile.fromJson)
        .whereType<DesktopControlProfile>()
        .toList(growable: false);
    if (profiles.isEmpty) return null;
    final active = value['activeId'];
    return DesktopControlProfileSet(
      profiles: profiles,
      activeId: profiles.any((profile) => profile.id == active)
          ? active as String
          : profiles.first.id,
    );
  }
}

final class DesktopControlProfileStore {
  static const _key = 'anytty.desktop.control.profiles.v1';

  Future<DesktopControlProfileSet> load() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(_key);
      if (raw != null && raw.isNotEmpty) {
        final parsed = DesktopControlProfileSet.fromJson(jsonDecode(raw));
        if (parsed != null) return parsed;
      }
      // Migrate the previous single-layout store into the first profile.
      final fallback = await DesktopControlConfigStore().load();
      final set = DesktopControlProfileSet(
        profiles: [
          DesktopControlProfile(id: 'default', name: '默认', config: fallback),
        ],
        activeId: 'default',
      );
      await save(set);
      return set;
    } catch (_) {
      return const DesktopControlProfileSet(
        profiles: [
          DesktopControlProfile(
            id: 'default',
            name: '默认',
            config: DesktopControlConfig.defaults,
          ),
        ],
        activeId: 'default',
      );
    }
  }

  Future<void> save(DesktopControlProfileSet set) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_key, jsonEncode(set.toJson()));
    } catch (_) {
      // A failed preference write must not break the control overlay.
    }
  }
}
