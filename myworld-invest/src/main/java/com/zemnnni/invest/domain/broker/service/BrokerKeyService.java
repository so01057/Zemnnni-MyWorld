/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerKeyService
 * @작성일 : 2026-06-15
 * @설명 : 증권사 API 키 CRUD 비즈니스 로직 (등록 시 AES-256 암호화)
 *         동일 증권사에 여러 계좌 등록 가능 — 계좌마다 nickname으로 구분.
 */
package com.zemnnni.invest.domain.broker.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.invest.domain.broker.dto.BrokerKeyRequest;
import com.zemnnni.invest.domain.broker.dto.BrokerKeyResponse;
import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import com.zemnnni.invest.domain.broker.repository.UserBrokerKeyRepository;
import com.zemnnni.invest.global.exception.InvestErrorCode;
import com.zemnnni.invest.global.integration.BrokerClientFactory;
import com.zemnnni.common.util.EncryptionUtil;
import lombok.extern.slf4j.Slf4j;

import java.time.LocalDateTime;
import java.util.List;

@Slf4j
public class BrokerKeyService {

    private final UserBrokerKeyRepository userBrokerKeyRepository;
    private final EncryptionUtil encryptionUtil;
    private final BrokerClientFactory brokerClientFactory;

    public BrokerKeyService(UserBrokerKeyRepository userBrokerKeyRepository,
                            EncryptionUtil encryptionUtil,
                            BrokerClientFactory brokerClientFactory) {
        this.userBrokerKeyRepository = userBrokerKeyRepository;
        this.encryptionUtil = encryptionUtil;
        this.brokerClientFactory = brokerClientFactory;
    }

    public List<BrokerKeyResponse> getMyKeys(String userId) {
        return userBrokerKeyRepository.findByUserIdAndUseYn(userId, YnUtils.Y)
                .stream()
                .map(BrokerKeyResponse::from)
                .toList();
    }

    /* 새 계좌 API 키 등록 — 동일 증권사에 여러 번 호출 가능 (다중 계좌) */
    public BrokerKeyResponse register(String userId, BrokerKeyRequest request) {
        brokerClientFactory.get(request.getBrokerCode());

        UserBrokerKey key = UserBrokerKey.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .brokerCode(request.getBrokerCode().toUpperCase())
                .appKey(encryptionUtil.encrypt(request.getAppKey()))
                .appSecret(encryptionUtil.encrypt(request.getAppSecret()))
                .accountNo(request.getAccountNo())
                .nickname(request.getNickname())
                .useYn(YnUtils.Y)
                .createDt(LocalDateTime.now())
                .build();

        UserBrokerKey saved = userBrokerKeyRepository.save(key);
        log.info("[BrokerKeyService] 브로커 키 등록 - userId: {}, broker: {}, nickname: {}", userId, request.getBrokerCode(), request.getNickname());
        return BrokerKeyResponse.from(saved);
    }

    /* 기존 계좌 API 키 수정 (앱키/시크릿/계좌번호/명칭 갱신) */
    public BrokerKeyResponse update(String userId, String id, BrokerKeyRequest request) {
        UserBrokerKey existing = userBrokerKeyRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(InvestErrorCode.BROKER_KEY_NOT_FOUND));
        if (!existing.getUserId().equals(userId)) {
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }

        if (request.getAppKey() != null && !request.getAppKey().isBlank()) {
            existing.setAppKey(encryptionUtil.encrypt(request.getAppKey()));
        }
        if (request.getAppSecret() != null && !request.getAppSecret().isBlank()) {
            existing.setAppSecret(encryptionUtil.encrypt(request.getAppSecret()));
        }
        if (request.getAccountNo() != null) {
            existing.setAccountNo(request.getAccountNo());
        }
        if (request.getNickname() != null) {
            existing.setNickname(request.getNickname());
        }
        existing.setModifyDt(LocalDateTime.now());

        UserBrokerKey saved = userBrokerKeyRepository.save(existing);
        log.info("[BrokerKeyService] 브로커 키 수정 - userId: {}, id: {}, nickname: {}", userId, id, request.getNickname());
        return BrokerKeyResponse.from(saved);
    }

    /* 명칭만 빠르게 변경 */
    public BrokerKeyResponse updateNickname(String userId, String id, String nickname) {
        UserBrokerKey existing = userBrokerKeyRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(InvestErrorCode.BROKER_KEY_NOT_FOUND));
        if (!existing.getUserId().equals(userId)) {
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }
        existing.setNickname(nickname);
        existing.setModifyDt(LocalDateTime.now());
        UserBrokerKey saved = userBrokerKeyRepository.save(existing);
        log.info("[BrokerKeyService] 브로커 키 명칭 변경 - userId: {}, id: {}, nickname: {}", userId, id, nickname);
        return BrokerKeyResponse.from(saved);
    }

    public void delete(String userId, String id) {
        UserBrokerKey key = userBrokerKeyRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(InvestErrorCode.BROKER_KEY_NOT_FOUND));
        if (!key.getUserId().equals(userId)) {
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }
        key.setUseYn(YnUtils.N);
        key.setModifyDt(LocalDateTime.now());
        userBrokerKeyRepository.save(key);
        log.info("[BrokerKeyService] 브로커 키 삭제 - userId: {}, id: {}", userId, id);
    }

    /* 복호화된 키 반환 (내부 용도 전용) */
    public List<UserBrokerKey> getDecryptedKeys(String userId) {
        return userBrokerKeyRepository.findByUserIdAndUseYn(userId, YnUtils.Y).stream().map(key -> {
            UserBrokerKey decrypted = UserBrokerKey.builder()
                    .id(key.getId())
                    .userId(key.getUserId())
                    .brokerCode(key.getBrokerCode())
                    .appKey(encryptionUtil.decrypt(key.getAppKey()))
                    .appSecret(encryptionUtil.decrypt(key.getAppSecret()))
                    .accountNo(key.getAccountNo())
                    .nickname(key.getNickname())
                    .useYn(key.getUseYn())
                    .createDt(key.getCreateDt())
                    .build();
            return decrypted;
        }).toList();
    }

    public List<String> supportedBrokers() {
        return brokerClientFactory.supportedBrokers();
    }
}
