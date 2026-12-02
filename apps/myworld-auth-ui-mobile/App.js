/* ==========================================================================
   [myworld-admin-mobile] React Native Admin Control Dashboard App Entry
   ========================================================================== */

import React, { useState } from 'react';
import { 
  StyleSheet, 
  Text, 
  View, 
  FlatList, 
  TouchableOpacity, 
  SafeAreaView, 
  StatusBar,
  Alert
} from 'react-native';

/* 1. 공통 디자인 시스템 토큰을 JS 테마 상수로 매핑 (Design Token HSL -> Hex 변환 브릿징) */
const theme = {
  colors: {
    bgBase: '#F9FAFB',        /* Toss style light background */
    bgSurface: '#FFFFFF',     /* White card surface */
    bgSurfaceAlt: '#F2F4F6',  /* Light gray surface */
    borderSubtle: '#E5E8EB',  /* Toss border */
    textPrimary: '#191F28',   /* Toss Cool Black */
    textSecondary: '#4E5968', /* Toss Cool Gray */
    textMuted: '#8B95A1',     /* Muted gray */
    primary: '#3182F6',       /* Toss Blue */
    success: '#23C96E',       /* Toss Green */
    danger: '#F04438',        /* Toss Red */
    warning: '#F2AB28'        /* Toss Yellow */
  },
  spacing: {
    xs: 8,
    sm: 12,
    md: 16,
    lg: 24,
    xl: 32
  },
  radius: {
    sm: 8,
    md: 12,
    lg: 16,
    xl: 24
  }
};

export default function App() {
  /* 2. 관리자용 모조 회원 데이터 상태 (ULID PK & Y/N 준수) */
  const [users, setUsers] = useState([
    {
      id: '01h7xy1n93z7t58v2x9w4d3p8a', /* 26자리 소문자 ULID */
      username: 'jaemin.shin',
      role: 'ADMIN',
      useYn: 'Y'
    },
    {
      id: '01h7xy2q18x9r47s6w1z5a8c2v',
      username: 'investor_alpha',
      role: 'PREMIUM',
      useYn: 'Y'
    },
    {
      id: '01h7xy3w45p3a98c8v2w9k1l4s',
      username: 'stock_trader99',
      role: 'USER',
      useYn: 'N'
    }
  ]);

  /* 3. 모바일 터치식 계정 활성 Y/N 토글 핸들러 */
  const toggleUseYn = (userId) => {
    setUsers(users.map(user => 
      user.id === userId ? { ...user, useYn: user.useYn === 'Y' ? 'N' : 'Y' } : user
    ));
  };

  /* 4. 모바일 터치식 역할 순환 변경 핸들러 (USER -> PREMIUM -> ADMIN -> USER 순환) */
  const cycleRole = (userId) => {
    setUsers(users.map(user => {
      if (user.id === userId) {
        let nextRole = 'USER';
        if (user.role === 'USER') {
          nextRole = 'PREMIUM';
        } else if (user.role === 'PREMIUM') {
          nextRole = 'ADMIN';
        }
        return { ...user, role: nextRole };
      }
      return user;
    }));
  };

  /* 5. 강제 탈퇴 터치 경고창 구현 */
  const confirmDeleteUser = (userId, username) => {
    Alert.alert(
      "경고: 강제 탈퇴",
      `${username} 회원을 플랫폼에서 완전히 강제 추방(물리 삭제) 하시겠습니까?`,
      [
        { text: "취소", style: "cancel" },
        { 
          text: "확인(DELETE)", 
          style: "destructive", 
          onPress: () => setUsers(users.filter(u => u.id !== userId)) 
        }
      ]
    );
  };

  /* 6. 개별 사용자 카드 렌더러 */
  const renderUserCard = ({ item }) => (
    <View style={styles.card}>
      {/* 카드 상단 헤더: 이름 및 삭제 아이콘 */}
      <View style={styles.cardHeader}>
        <Text style={styles.username}>{item.username}</Text>
        <TouchableOpacity onPress={() => confirmDeleteUser(item.id, item.username)}>
          <Text style={styles.deleteText}>추방</Text>
        </TouchableOpacity>
      </View>

      {/* 카드 미들: ULID 식별자 */}
      <Text style={styles.ulidText}>{item.id}</Text>

      {/* 카드 하단 액션 버튼 배치 */}
      <View style={styles.cardActions}>
        {/* 활성 여부 토글 단추 */}
        <TouchableOpacity 
          onPress={() => toggleUseYn(item.id)}
          style={[
            styles.actionButton, 
            { backgroundColor: item.useYn === 'Y' ? 'rgba(35, 201, 110, 0.1)' : 'rgba(240, 68, 56, 0.1)' }
          ]}
        >
          <Text style={[
            styles.actionButtonText, 
            { color: item.useYn === 'Y' ? theme.colors.success : theme.colors.danger }
          ]}>
            상태: {item.useYn === 'Y' ? '활성 (Y)' : '잠금 (N)'}
          </Text>
        </TouchableOpacity>

        {/* 권한 순환 단추 */}
        <TouchableOpacity 
          onPress={() => cycleRole(item.id)}
          style={[styles.actionButton, { backgroundColor: 'rgba(49, 130, 246, 0.1)' }]}
        >
          <Text style={[styles.actionButtonText, { color: theme.colors.primary }]}>
            권한: {item.role}
          </Text>
        </TouchableOpacity>
      </View>
    </View>
  );

  return (
    <SafeAreaView style={styles.container}>
      <StatusBar barStyle="dark-content" backgroundColor={theme.colors.bgSurface} />
      
      {/* 앱 모바일 헤더 */}
      <View style={styles.header}>
        <Text style={styles.headerTitle}>myworld mobile</Text>
        <Text style={styles.headerSubtitle}>인증 실시간 모니터</Text>
      </View>

      {/* 실시간 감시 스코어 카드 */}
      <View style={styles.statContainer}>
        <View style={styles.statBox}>
          <Text style={styles.statLabel}>총 계정</Text>
          <Text style={styles.statValue}>{users.length}</Text>
        </View>
        <View style={styles.statBox}>
          <Text style={styles.statLabel}>활성</Text>
          <Text style={[styles.statValue, { color: theme.colors.success }]}>
            {users.filter(u => u.useYn === 'Y').length}
          </Text>
        </View>
        <View style={styles.statBox}>
          <Text style={styles.statLabel}>구독</Text>
          <Text style={[styles.statValue, { color: theme.colors.warning }]}>
            {users.filter(u => u.role === 'PREMIUM').length}
          </Text>
        </View>
      </View>

      {/* 리스트 본문 */}
      <FlatList
        data={users}
        keyExtractor={(item) => item.id}
        renderItem={renderUserCard}
        contentContainerStyle={styles.listContent}
        ListEmptyComponent={
          <View style={styles.emptyView}>
            <Text style={styles.emptyText}>등록된 가입 유저가 존재하지 않습니다.</Text>
          </View>
        }
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: theme.colors.bgBase,
  },
  header: {
    backgroundColor: theme.colors.bgSurface,
    paddingVertical: theme.spacing.md,
    paddingHorizontal: theme.spacing.lg,
    borderBottomWidth: 1,
    borderBottomColor: theme.colors.borderSubtle,
    alignItems: 'center'
  },
  headerTitle: {
    color: theme.colors.primary,
    fontSize: 22,
    fontWeight: '800',
  },
  headerSubtitle: {
    color: theme.colors.textSecondary,
    fontSize: 13,
    marginTop: 4
  },
  statContainer: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    paddingHorizontal: theme.spacing.md,
    marginTop: theme.spacing.md,
    marginBottom: theme.spacing.xs
  },
  statBox: {
    flex: 1,
    backgroundColor: theme.colors.bgSurface,
    borderRadius: theme.radius.md,
    paddingVertical: theme.spacing.sm,
    paddingHorizontal: theme.spacing.xs,
    alignItems: 'center',
    marginHorizontal: 4,
    borderWidth: 1,
    borderColor: theme.colors.borderSubtle,
    shadowColor: '#000000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.02,
    shadowRadius: 4,
    elevation: 1
  },
  statLabel: {
    color: theme.colors.textMuted,
    fontSize: 11,
    fontWeight: '600'
  },
  statValue: {
    color: theme.colors.textPrimary,
    fontSize: 20,
    fontWeight: '800',
    marginTop: 2
  },
  listContent: {
    padding: theme.spacing.md
  },
  card: {
    backgroundColor: theme.colors.bgSurface,
    borderRadius: theme.radius.lg,
    padding: theme.spacing.md,
    marginBottom: theme.spacing.md,
    borderWidth: 1,
    borderColor: theme.colors.borderSubtle,
    shadowColor: '#000000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.04,
    shadowRadius: 8,
    elevation: 2
  },
  cardHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: 6
  },
  username: {
    color: theme.colors.textPrimary,
    fontSize: 17,
    fontWeight: '700'
  },
  deleteText: {
    color: theme.colors.danger,
    fontSize: 13,
    fontWeight: '700'
  },
  ulidText: {
    color: theme.colors.textMuted,
    fontFamily: 'monospace',
    fontSize: 11,
    marginBottom: theme.spacing.md
  },
  cardActions: {
    flexDirection: 'row',
    justifyContent: 'space-between'
  },
  actionButton: {
    flex: 0.48,
    paddingVertical: 10,
    borderRadius: theme.radius.md,
    alignItems: 'center',
    justifyContent: 'center'
  },
  actionButtonText: {
    fontSize: 13,
    fontWeight: '700'
  },
  emptyView: {
    alignItems: 'center',
    marginTop: 40
  },
  emptyText: {
    color: theme.colors.textMuted,
    fontSize: 14
  }
});
