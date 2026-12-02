/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerClientFactory
 * @작성일 : 2026-06-15
 * @설명 : 브로커 코드로 적합한 클라이언트를 반환하는 팩토리
 */
package com.zemnnni.invest.global.integration;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.invest.global.exception.InvestErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.stream.Collectors;

@Slf4j
@Component
public class BrokerClientFactory {

    private final Map<String, BrokerClient> clientMap;

    public BrokerClientFactory(List<BrokerClient> clients) {
        this.clientMap = clients.stream()
                .collect(Collectors.toMap(BrokerClient::getBrokerCode, Function.identity()));
        log.info("[BrokerClientFactory] 등록된 브로커 클라이언트: {}", clientMap.keySet());
    }

    public BrokerClient get(String brokerCode) {
        BrokerClient client = clientMap.get(brokerCode.toUpperCase());
        if (client == null) {
            throw new ZemnnniException(InvestErrorCode.UNSUPPORTED_BROKER, brokerCode);
        }
        return client;
    }

    public List<String> supportedBrokers() {
        return List.copyOf(clientMap.keySet());
    }
}
