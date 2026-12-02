/* ==========================================================================
   [myworld-auth] 회원 정보 상세 조회 응답 DTO 클래스 (UserDetailResponse.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.dto;

import com.zemnnni.auth.domain.user.entity.User;
import lombok.*;

/**
 * [UserDetailResponse] 회원 상세 조회 및 라이브 대시보드 연동용 응답 DTO 객체.
 *
 * <p>이 객체는 Thin Client 설계 지침에 의거하여, 화면이 복잡한 렌더링 연산을 수행하지 않도록
 * 필요한 계정 속성과 권한 정보를 최종 완성형 텍스트로 보관해 전달합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-02
 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserDetailResponse {

    private String id;
    private String loginId;
    private String nickname;
    private String status;
    private String useYn; /* Boolean 배제: VARCHAR(1) 'Y'/'N' 매핑 전달 */
    private String role;  /* USER, PREMIUM, ADMIN 등 실기 바인딩용 권한 텍스트 */

    /**
     * DTO <-> Entity 변환은 수동 팩토리 매핑(Manual Mapping) 방식을 채택합니다.
     * 팀 가이드라인 규칙에 맞춰 정적 팩토리 메소드명을 'of'로 통일하여 캡슐화합니다.
     *
     * @param user 회원 엔티티 객체
     * @param role 해당 회원이 소속된 대표 권한 등급 명칭
     * @return 가공 완료된 UserDetailResponse DTO 인스턴스
     */
    public static UserDetailResponse of(final User user, final String role) {
        return UserDetailResponse.builder()
                .id(user.getId())
                .loginId(user.getLoginId())
                .nickname(user.getNickname())
                .status(user.getStatus())
                .useYn(user.getUseYn())
                .role(role)
                .build();
    }
}
