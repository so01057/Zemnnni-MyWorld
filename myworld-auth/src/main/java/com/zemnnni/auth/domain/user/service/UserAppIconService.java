package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.dto.UserAppIconResponse;
import com.zemnnni.auth.domain.user.entity.AppDefaultIcon;
import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import com.zemnnni.auth.domain.user.repository.AppDefaultIconRepository;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.storage.StorageClient;
import com.zemnnni.common.util.UlidUtils;
import lombok.extern.slf4j.Slf4j;
import net.coobird.thumbnailator.Thumbnails;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.multipart.MultipartFile;

import javax.imageio.ImageIO;
import java.awt.image.BufferedImage;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.time.LocalDateTime;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;

/**
 * [UserAppIconService] 사용자별 · 앱별 커스텀 PWA 아이콘 업로드/조회/삭제 및
 * 공개 manifest.json 동적 생성을 담당하는 비즈니스 서비스 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-08
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class UserAppIconService {

    /* 1차 적용 앱 - 나머지 앱은 이후 이 Set만 확장하면 됨 */
    private static final Set<String> ALLOWED_APP_KEYS = Set.of("invest", "portfolio", "plan");
    /* 관리자가 전역 기본 아이콘을 저장할 때 쓰는 스토리지 경로 접두사 - 사용자 ID 자리를 고정 문자열로 대체 */
    private static final String GLOBAL_STORAGE_NAMESPACE = "_global";
    private static final Set<String> ALLOWED_CONTENT_TYPES = Set.of("image/png", "image/jpeg", "image/webp");
    private static final int[] ICON_SIZES = {192, 512, 180};
    private static final long MAX_FILE_SIZE = 5L * 1024 * 1024; /* 5MB */
    private static final int MIN_RESOLUTION = 256;

    /* apps/{invest,portfolio}-ui-web/public/manifest.json 의 정적 메타를 그대로 옮겨온 것.
       앱이 2개뿐이라 별도 설정 파일 분리 없이 하드코딩으로 관리.
       manifest는 게이트웨이(다른 origin)에서 서빙되므로, icons/start_url/scope는 반드시
       프론트엔드 origin을 붙인 절대경로여야 한다 - 상대경로는 manifest URL 기준으로 풀려서
       엉뚱한 도메인(api.zemnnni.com)을 가리키게 되고, 그러면 브라우저가 설치 자체를 거부한다. */
    private final Map<String, Map<String, Object>> appManifestMeta;

    private final UserAppIconRepository userAppIconRepository;
    private final AppDefaultIconRepository appDefaultIconRepository;
    private final UserRowLock userRowLock;

    /* 오브젝트 스토리지 미설정(STORAGE_ENDPOINT 공백) 시 StorageAutoConfiguration이 빈 자체를
       생성하지 않으므로 Optional로 주입받는다 - 없으면 업로드/조회 API만 명확히 실패시킨다 */
    private final Optional<StorageClient> storageClient;

    public UserAppIconService(UserAppIconRepository userAppIconRepository,
                               AppDefaultIconRepository appDefaultIconRepository,
                               UserRowLock userRowLock,
                               Optional<StorageClient> storageClient,
                               @Value("${myworld.frontend.invest-url:https://invest.zemnnni.com}") String investFrontendUrl,
                               @Value("${myworld.frontend.portfolio-url:https://portfolio.zemnnni.com}") String portfolioFrontendUrl,
                               @Value("${myworld.frontend.plan-url:https://plan.zemnnni.com}") String planFrontendUrl) {
        this.userAppIconRepository = userAppIconRepository;
        this.appDefaultIconRepository = appDefaultIconRepository;
        this.userRowLock = userRowLock;
        this.storageClient = storageClient;
        this.appManifestMeta = Map.of(
                "invest", buildMeta("myworld Invest", "Invest", "#0d1117", "#059669", investFrontendUrl),
                "portfolio", buildMeta("myworld Portfolio", "Portfolio", "#0d1117", "#0070f3", portfolioFrontendUrl),
                "plan", buildMeta("myworld Plan", "Plan", "#0d1117", "#3172E0", planFrontendUrl)
        );
    }

    private StorageClient requireStorageClient() {
        return storageClient.orElseThrow(() ->
                new ZemnnniException(AuthErrorCode.ICON_STORAGE_UNAVAILABLE));
    }

    /**
     * 로그인된 회원 본인의 특정 앱 커스텀 아이콘 정보를 조회합니다.
     * 업로드 이력이 없으면 uploaded=false 로 응답합니다.
     */
    public UserAppIconResponse getIcon(final String userId, final String appKey) {
        validateAppKey(appKey);
        return userAppIconRepository.findByUserIdAndAppKeyAndStatus(userId, appKey, IconStatus.ACTIVE.value())
                .map(this::toResponse)
                .orElseGet(() -> UserAppIconResponse.builder().appKey(appKey).uploaded(false).build());
    }

    /**
     * 새 아이콘을 업로드합니다. 192/512/180 3개 사이즈의 PNG를 리사이즈하여 스토리지에 올린 뒤,
     * 사용자 행을 잠그고 기존 ACTIVE 레코드를 ORPHANED로 전환하며 신규 ACTIVE 레코드를 생성합니다.
     * 스토리지에 올리는 동안에는 잠그지 않습니다. 이미 탈퇴한 회원이면 올린 파일을 지우고 없는 회원과 같게 답합니다.
     */
    @Transactional
    public UserAppIconResponse uploadIcon(final String userId, final String appKey, final MultipartFile file) {
        validateAppKey(appKey);
        log.debug("[UserAppIconService] 아이콘 업로드 시작 - User: {}, App: {}", userId, appKey);

        BufferedImage source = validateAndReadImage(file);

        final String id = UlidUtils.generate();
        final String storagePrefix = "icons/" + userId + "/" + appKey + "/" + id + "/";

        final StorageClient client = requireStorageClient();
        for (int size : ICON_SIZES) {
            byte[] resized = resizeSquare(source, size);
            client.upload(storagePrefix + "icon-" + size + ".png", resized, "image/png");
        }

        try {
            return toResponse(replaceIcon(userId, appKey, id, storagePrefix));
        } catch (RuntimeException e) {
            deleteUploadedFiles(client, id, storagePrefix);
            throw e;
        }
    }

    private UserAppIcon replaceIcon(final String userId, final String appKey, final String id, final String storagePrefix) {
        userRowLock.lockActiveUser(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        userAppIconRepository.findByUserIdAndAppKeyAndStatus(userId, appKey, IconStatus.ACTIVE.value())
                .ifPresent(this::markOrphaned);

        UserAppIcon icon = UserAppIcon.builder()
                .id(id)
                .userId(userId)
                .appKey(appKey)
                .storagePrefix(storagePrefix)
                .status(IconStatus.ACTIVE.value())
                .build();

        UserAppIcon saved = userAppIconRepository.save(icon);
        log.info("[UserAppIconService] 아이콘 업로드 완료 - User: {}, App: {}, Id: {}", userId, appKey, id);
        return saved;
    }

    /* 저장하지 못한 아이콘의 파일은 줄이 없어 정리 배치가 찾지 못하므로 바로 지운다. 지우지 못해도 처음 오류로 답한다.
       로그에는 아이콘 id와 예외 종류만 남긴다 */
    private void deleteUploadedFiles(final StorageClient client, final String id, final String storagePrefix) {
        try {
            for (int size : ICON_SIZES) {
                client.delete(storagePrefix + "icon-" + size + ".png");
            }
        } catch (RuntimeException e) {
            log.warn("[UserAppIconService] 저장하지 못한 아이콘의 파일 삭제 실패 - Id: {}, 원인: {}", id, e.getClass().getSimpleName());
        }
    }

    /**
     * 현재 ACTIVE 아이콘을 즉시 ORPHANED로 전환합니다. 스토리지 오브젝트 삭제는
     * 정리 배치(UserAppIconCleanupScheduler)가 유예기간 경과 후 수행합니다.
     */
    @Transactional
    public void deleteIcon(final String userId, final String appKey) {
        validateAppKey(appKey);
        userAppIconRepository.findByUserIdAndAppKeyAndStatus(userId, appKey, IconStatus.ACTIVE.value())
                .ifPresentOrElse(this::markOrphaned, () -> {
                    throw new ZemnnniException(AuthErrorCode.ICON_NOT_FOUND);
                });
    }

    /**
     * 관리자가 설정한 앱 전역 기본 아이콘을 조회합니다. 설정된 적 없으면 uploaded=false로 응답합니다.
     */
    public UserAppIconResponse getGlobalIcon(final String appKey) {
        validateAppKey(appKey);
        return appDefaultIconRepository.findByAppKey(appKey)
                .map(this::toGlobalResponse)
                .orElseGet(() -> UserAppIconResponse.builder().appKey(appKey).uploaded(false).build());
    }

    /**
     * 관리자가 앱 전역 기본 아이콘을 업로드합니다. appKey당 한 행만 유지하며, 기존에 설정된
     * 아이콘이 있으면 새 파일 업로드 완료 후 이전 스토리지 오브젝트를 정리합니다.
     * 사용자별 커스텀 아이콘(UserAppIcon)이 없는 사용자에게 이 아이콘이 대신 노출됩니다.
     */
    @Transactional
    public UserAppIconResponse uploadGlobalIcon(final String appKey, final MultipartFile file, final String adminUserId) {
        validateAppKey(appKey);
        log.debug("[UserAppIconService] 전역 기본 아이콘 업로드 시작 - App: {}", appKey);

        BufferedImage source = validateAndReadImage(file);
        final Optional<AppDefaultIcon> existing = appDefaultIconRepository.findByAppKey(appKey);

        final String id = UlidUtils.generate();
        final String storagePrefix = "icons/" + GLOBAL_STORAGE_NAMESPACE + "/" + appKey + "/" + id + "/";

        final StorageClient client = requireStorageClient();
        for (int size : ICON_SIZES) {
            byte[] resized = resizeSquare(source, size);
            client.upload(storagePrefix + "icon-" + size + ".png", resized, "image/png");
        }

        AppDefaultIcon icon = existing.orElseGet(() -> AppDefaultIcon.builder().id(id).appKey(appKey).build());
        final String previousStoragePrefix = existing.map(AppDefaultIcon::getStoragePrefix).orElse(null);
        icon.setStoragePrefix(storagePrefix);
        AppDefaultIcon saved = appDefaultIconRepository.save(icon);

        if (previousStoragePrefix != null) {
            for (int size : ICON_SIZES) {
                client.delete(previousStoragePrefix + "icon-" + size + ".png");
            }
        }

        log.info("[UserAppIconService] 전역 기본 아이콘 업로드 완료 - App: {}", appKey);
        return toGlobalResponse(saved);
    }

    /**
     * 관리자가 설정한 앱 전역 기본 아이콘을 삭제하고 정적 SVG 폴백으로 되돌립니다.
     */
    @Transactional
    public void deleteGlobalIcon(final String appKey) {
        validateAppKey(appKey);
        AppDefaultIcon icon = appDefaultIconRepository.findByAppKey(appKey)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.ICON_NOT_FOUND));

        final StorageClient client = requireStorageClient();
        for (int size : ICON_SIZES) {
            client.delete(icon.getStoragePrefix() + "icon-" + size + ".png");
        }
        appDefaultIconRepository.delete(icon);
        log.info("[UserAppIconService] 전역 기본 아이콘 삭제 완료 - App: {}", appKey);
    }

    /**
     * 인증 없이 브라우저가 직접 fetch하는 공개 manifest.json을 생성합니다.
     * ACTIVE 아이콘이 있으면 업로드된 PNG 3종을, 없으면 기존 정적 SVG 아이콘으로 폴백합니다.
     */
    public Map<String, Object> getManifest(final String userId, final String appKey) {
        validateAppKey(appKey);
        Map<String, Object> meta = appManifestMeta.get(appKey);
        String frontendUrl = (String) meta.get("frontendUrl");

        Map<String, Object> manifest = new LinkedHashMap<>();
        manifest.put("name", meta.get("name"));
        manifest.put("short_name", meta.get("shortName"));
        manifest.put("start_url", frontendUrl + "/");
        manifest.put("scope", frontendUrl + "/");
        manifest.put("display", "standalone");
        manifest.put("orientation", "any");
        manifest.put("background_color", meta.get("backgroundColor"));
        manifest.put("theme_color", meta.get("themeColor"));
        manifest.put("icons", buildIcons(userId, appKey, frontendUrl));
        return manifest;
    }

    /* 우선순위: 사용자별 커스텀 아이콘 → 관리자가 설정한 앱 전역 기본 아이콘 → 정적 SVG 폴백 */
    private List<Map<String, String>> buildIcons(final String userId, final String appKey, final String frontendUrl) {
        Optional<String> userStoragePrefix = userAppIconRepository.findByUserIdAndAppKeyAndStatus(userId, appKey, IconStatus.ACTIVE.value())
                .map(UserAppIcon::getStoragePrefix);
        Optional<String> storagePrefix = userStoragePrefix.isPresent()
                ? userStoragePrefix
                : appDefaultIconRepository.findByAppKey(appKey).map(AppDefaultIcon::getStoragePrefix);

        return storagePrefix
                .map(prefix -> List.of(
                        iconEntry(requireStorageClient().getPublicUrl(prefix + "icon-192.png"), "192x192", "any"),
                        iconEntry(requireStorageClient().getPublicUrl(prefix + "icon-512.png"), "512x512", "any")
                ))
                .orElseGet(() -> List.of(
                        iconEntry(frontendUrl + "/icon-192.svg", "192x192", "any"),
                        iconEntry(frontendUrl + "/icon-512.svg", "512x512", "maskable")
                ));
    }

    private Map<String, String> iconEntry(final String src, final String sizes, final String purpose) {
        Map<String, String> entry = new LinkedHashMap<>();
        entry.put("src", src);
        entry.put("sizes", sizes);
        entry.put("type", src.endsWith(".svg") ? "image/svg+xml" : "image/png");
        entry.put("purpose", purpose);
        return entry;
    }

    private void markOrphaned(final UserAppIcon icon) {
        icon.setStatus(IconStatus.ORPHANED.value());
        icon.setOrphanedDt(LocalDateTime.now());
        userAppIconRepository.save(icon);
        log.info("[UserAppIconService] 기존 아이콘 ORPHANED 전환 - Id: {}", icon.getId());
    }

    private void validateAppKey(final String appKey) {
        if (appKey == null || !ALLOWED_APP_KEYS.contains(appKey)) {
            throw new ZemnnniException(AuthErrorCode.ICON_APP_UNSUPPORTED, appKey);
        }
    }

    private BufferedImage validateAndReadImage(final MultipartFile file) {
        if (file == null || file.isEmpty()) {
            throw new ZemnnniException(AuthErrorCode.ICON_FILE_EMPTY);
        }
        if (file.getSize() > MAX_FILE_SIZE) {
            throw new ZemnnniException(AuthErrorCode.ICON_FILE_TOO_LARGE);
        }
        if (file.getContentType() == null || !ALLOWED_CONTENT_TYPES.contains(file.getContentType())) {
            throw new ZemnnniException(AuthErrorCode.ICON_FILE_TYPE_UNSUPPORTED);
        }

        final BufferedImage image;
        try {
            image = ImageIO.read(new ByteArrayInputStream(file.getBytes()));
        } catch (IOException e) {
            throw new ZemnnniException(AuthErrorCode.ICON_FILE_UNREADABLE, e);
        }
        if (image == null) {
            throw new ZemnnniException(AuthErrorCode.ICON_FILE_INVALID);
        }
        if (image.getWidth() < MIN_RESOLUTION || image.getHeight() < MIN_RESOLUTION) {
            throw new ZemnnniException(AuthErrorCode.ICON_RESOLUTION_TOO_LOW, MIN_RESOLUTION);
        }
        return image;
    }

    /* 중앙 기준 정사각형으로 크롭한 뒤 지정 크기의 PNG로 리사이즈 */
    private byte[] resizeSquare(final BufferedImage source, final int size) {
        int min = Math.min(source.getWidth(), source.getHeight());
        int x = (source.getWidth() - min) / 2;
        int y = (source.getHeight() - min) / 2;
        BufferedImage square = source.getSubimage(x, y, min, min);

        try {
            ByteArrayOutputStream baos = new ByteArrayOutputStream();
            Thumbnails.of(square).size(size, size).outputFormat("png").toOutputStream(baos);
            return baos.toByteArray();
        } catch (IOException e) {
            throw new IllegalStateException("아이콘 리사이즈 처리 중 오류가 발생했습니다.", e);
        }
    }

    private UserAppIconResponse toResponse(final UserAppIcon icon) {
        final StorageClient client = requireStorageClient();
        return UserAppIconResponse.builder()
                .appKey(icon.getAppKey())
                .uploaded(true)
                .iconUrl192(client.getPublicUrl(icon.getStoragePrefix() + "icon-192.png"))
                .iconUrl512(client.getPublicUrl(icon.getStoragePrefix() + "icon-512.png"))
                .iconUrl180(client.getPublicUrl(icon.getStoragePrefix() + "icon-180.png"))
                .build();
    }

    private UserAppIconResponse toGlobalResponse(final AppDefaultIcon icon) {
        final StorageClient client = requireStorageClient();
        return UserAppIconResponse.builder()
                .appKey(icon.getAppKey())
                .uploaded(true)
                .iconUrl192(client.getPublicUrl(icon.getStoragePrefix() + "icon-192.png"))
                .iconUrl512(client.getPublicUrl(icon.getStoragePrefix() + "icon-512.png"))
                .iconUrl180(client.getPublicUrl(icon.getStoragePrefix() + "icon-180.png"))
                .build();
    }

    private static Map<String, Object> buildMeta(String name, String shortName, String backgroundColor, String themeColor, String frontendUrl) {
        Map<String, Object> meta = new LinkedHashMap<>();
        meta.put("name", name);
        meta.put("shortName", shortName);
        meta.put("frontendUrl", frontendUrl);
        meta.put("backgroundColor", backgroundColor);
        meta.put("themeColor", themeColor);
        return meta;
    }
}
