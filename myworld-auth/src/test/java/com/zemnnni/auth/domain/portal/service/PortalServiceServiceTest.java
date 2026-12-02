package com.zemnnni.auth.domain.portal.service;

import com.zemnnni.auth.domain.portal.dto.PortalServiceRequest;
import com.zemnnni.auth.domain.portal.dto.PortalServiceResponse;
import com.zemnnni.auth.domain.portal.entity.PortalService;
import com.zemnnni.auth.domain.portal.repository.PortalServiceRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : PortalServiceServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 컨트롤러에서 옮긴 포털 서비스 등록·수정 — 필수값 검증, 기본값, 부분 수정(null은 그대로) (A-5d)
 */
@ExtendWith(MockitoExtension.class)
class PortalServiceServiceTest {

    @Mock
    private PortalServiceRepository portalServiceRepository;

    @InjectMocks
    private PortalServiceService service;

    @Test
    @DisplayName("등록 시 serviceKey·name·url이 없으면 그 필드 이름으로 REQUIRED_FIELD_MISSING")
    void createRequiresFields() {
        PortalServiceRequest request = new PortalServiceRequest();
        request.setServiceKey("invest");
        request.setName("투자");

        assertThatThrownBy(() -> service.create(request))
                .isInstanceOf(ZemnnniException.class)
                .satisfies(e -> {
                    ZemnnniException ze = (ZemnnniException) e;
                    assertThat(ze.getErrorCode()).isEqualTo(AuthErrorCode.REQUIRED_FIELD_MISSING);
                    assertThat(ze.getDetailMessageArguments()).containsExactly("url");
                });
    }

    @Test
    @DisplayName("등록 시 노출 여부 Y, 상태 ACTIVE, 정렬 0이 기본값이다")
    void createAppliesDefaults() {
        PortalServiceRequest request = new PortalServiceRequest();
        request.setServiceKey("invest");
        request.setName("투자");
        request.setUrl("https://invest.example.com");

        PortalServiceResponse response = service.create(request);

        assertThat(response.id()).hasSize(26);
        assertThat(response.visibleYn()).isEqualTo("Y");
        assertThat(response.status()).isEqualTo("ACTIVE");
        assertThat(response.sortOrder()).isZero();
    }

    @Test
    @DisplayName("수정 시 보낸 필드만 바뀌고 null인 필드는 그대로다")
    void updateIsPartial() {
        PortalService existing = PortalService.builder().id("svc1").serviceKey("invest").name("투자").url("https://a").sortOrder(3).build();
        given(portalServiceRepository.findById("svc1")).willReturn(Optional.of(existing));
        PortalServiceRequest request = new PortalServiceRequest();
        request.setName("투자 대시보드");

        PortalServiceResponse response = service.update("svc1", request);

        assertThat(response.name()).isEqualTo("투자 대시보드");
        assertThat(response.url()).isEqualTo("https://a");
        assertThat(response.sortOrder()).isEqualTo(3);
    }
}
