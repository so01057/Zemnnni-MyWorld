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

import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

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
    @DisplayName("등록·수정의 길이·문자 검사")
    void textShape() {
        PortalServiceRequest tooLong = new PortalServiceRequest();
        tooLong.setServiceKey("k".repeat(51));
        PortalServiceRequest withControl = new PortalServiceRequest();
        withControl.setName("t82\u0000");
        PortalServiceRequest singleLine = new PortalServiceRequest();
        singleLine.setUrl("https://example.com/\n");
        PortalServiceRequest description = new PortalServiceRequest();
        description.setDescription("t82\u0000");

        PortalServiceRequest invisibleName = new PortalServiceRequest();
        invisibleName.setName("t82" + (char) 0x200B);
        PortalServiceRequest invisibleKey = new PortalServiceRequest();
        invisibleKey.setServiceKey("t82" + (char) 0x202E);
        PortalServiceRequest invisibleDescription = new PortalServiceRequest();
        invisibleDescription.setDescription("t82" + (char) 0x2028);
        PortalServiceRequest invisibleCategory = new PortalServiceRequest();
        invisibleCategory.setCategory("t82" + (char) 0xFEFF);

        PortalServiceRequest joinerKey = new PortalServiceRequest();
        joinerKey.setServiceKey("t82" + (char) 0x200D + "key");
        PortalServiceRequest nonJoinerKey = new PortalServiceRequest();
        nonJoinerKey.setServiceKey("t82" + (char) 0x200C + "key");

        for (PortalServiceRequest request : List.of(tooLong, withControl, singleLine, description,
                invisibleName, invisibleKey, invisibleDescription, invisibleCategory, joinerKey, nonJoinerKey)) {
            AuthErrorCode expected = request == tooLong ? AuthErrorCode.FIELD_TOO_LONG : AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED;
            assertThatThrownBy(() -> service.create(request))
                    .isInstanceOf(ZemnnniException.class)
                    .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
            assertThatThrownBy(() -> service.update("01hqp15svc0000000000000000", request))
                    .isInstanceOf(ZemnnniException.class)
                    .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
        }
        org.mockito.Mockito.verifyNoInteractions(portalServiceRepository);
    }

    @Test
    @DisplayName("설명은 여러 줄을 받는다")
    void descriptionAcceptsLines() {
        PortalServiceRequest request = new PortalServiceRequest();
        request.setServiceKey("t82");
        request.setName("t82");
        request.setUrl("https://example.com");
        request.setDescription("첫 줄\n둘째 줄\t끝");

        assertThat(service.create(request).description()).isEqualTo("첫 줄\n둘째 줄\t끝");
    }

    @Test
    @DisplayName("이름·설명·분류는 U+200C와 U+200D를 받는다")
    void freeTextAcceptsJoiners() {
        String family = new String(Character.toChars(0x1F468)) + (char) 0x200D + new String(Character.toChars(0x1F469))
                + (char) 0x200D + new String(Character.toChars(0x1F467));
        PortalServiceRequest request = new PortalServiceRequest();
        request.setServiceKey("t82");
        request.setName("t82 " + family);
        request.setUrl("https://example.com");
        request.setDescription(family + "\n" + "t82" + (char) 0x200C + "설명");
        request.setCategory(family);

        PortalServiceResponse response = service.create(request);

        assertThat(response.name()).isEqualTo("t82 " + family);
        assertThat(response.description()).isEqualTo(family + "\n" + "t82" + (char) 0x200C + "설명");
        assertThat(response.category()).isEqualTo(family);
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

    @Test
    @DisplayName("보이는 목록은 노출 여부 Y인 줄만 읽고 전체 조회를 부르지 않는다")
    void getVisibleServicesReadsVisibleOnly() {
        PortalService shown = PortalService.builder().id("svc1").serviceKey("shown").name("보임").url("https://a").visibleYn("Y").build();
        given(portalServiceRepository.findAllByVisibleYnOrderBySortOrderAscNameAsc("Y")).willReturn(List.of(shown));

        List<PortalServiceResponse> responses = service.getVisibleServices();

        assertThat(responses).extracting(PortalServiceResponse::serviceKey).containsExactly("shown");
        verify(portalServiceRepository, never()).findAllByOrderBySortOrderAscNameAsc();
    }

    @Test
    @DisplayName("전체 목록은 숨긴 줄까지 준다")
    void getAllServicesIncludesHidden() {
        PortalService shown = PortalService.builder().id("svc1").serviceKey("shown").name("보임").url("https://a").visibleYn("Y").build();
        PortalService hidden = PortalService.builder().id("svc2").serviceKey("hidden").name("숨김").url("https://b").visibleYn("N").build();
        given(portalServiceRepository.findAllByOrderBySortOrderAscNameAsc()).willReturn(List.of(shown, hidden));

        List<PortalServiceResponse> responses = service.getAllServices();

        assertThat(responses).extracting(PortalServiceResponse::visibleYn).containsExactly("Y", "N");
    }
}
