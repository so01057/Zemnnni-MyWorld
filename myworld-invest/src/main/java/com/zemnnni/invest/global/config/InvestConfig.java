/**
 * @작성자 : jaemin.shin
 * @파일명 : InvestConfig
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 핵심 빈 등록
 */
package com.zemnnni.invest.global.config;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.meilisearch.sdk.Client;
import com.meilisearch.sdk.Config;
import org.springframework.jdbc.core.JdbcTemplate;
import com.zemnnni.invest.domain.broker.repository.BrokerApiConfigRepository;
import com.zemnnni.invest.domain.broker.repository.UserBrokerKeyRepository;
import com.zemnnni.invest.domain.broker.service.BrokerKeyService;
import com.zemnnni.invest.domain.dashboard.service.DashboardService;
import com.zemnnni.invest.domain.notification.repository.NotificationSettingRepository;
import com.zemnnni.invest.domain.notification.repository.UserKakaoAuthRepository;
import com.zemnnni.invest.domain.notification.repository.WatchStockRepository;
import com.zemnnni.invest.domain.notification.service.*;
import com.zemnnni.invest.domain.stock.repository.StockMasterRepository;
import com.zemnnni.invest.domain.stock.service.StockChartService;
import com.zemnnni.invest.domain.stock.service.StockDetailService;
import com.zemnnni.invest.domain.stock.service.StockMasterSyncService;
import com.zemnnni.invest.domain.order.service.OrderService;
import com.zemnnni.invest.global.cache.BrokerApiConfigCache;
import com.zemnnni.invest.global.cache.BrokerApiConfigLoader;
import com.zemnnni.invest.global.integration.BrokerClientFactory;
import com.zemnnni.common.mail.EmailNotificationService;
import com.zemnnni.common.util.EncryptionUtil;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.EnableScheduling;

@Configuration
@EnableScheduling
public class InvestConfig {

    @Bean
    public BrokerApiConfigCache brokerApiConfigCache() {
        return new BrokerApiConfigCache();
    }

    @Bean
    public BrokerApiConfigLoader brokerApiConfigLoader(BrokerApiConfigRepository dao,
                                                        BrokerApiConfigCache cache) {
        return new BrokerApiConfigLoader(dao, cache);
    }

    @Bean
    public BrokerKeyService brokerKeyService(UserBrokerKeyRepository userBrokerKeyRepository,
                                             EncryptionUtil encryptionUtil,
                                             BrokerClientFactory brokerClientFactory) {
        return new BrokerKeyService(userBrokerKeyRepository, encryptionUtil, brokerClientFactory);
    }

    @Bean
    public DashboardService dashboardService(BrokerKeyService brokerKeyService,
                                             BrokerClientFactory brokerClientFactory) {
        return new DashboardService(brokerKeyService, brokerClientFactory);
    }

    @Bean
    public StockChartService stockChartService(StockMasterRepository stockMasterRepository,
                                               ObjectMapper objectMapper,
                                               BrokerKeyService brokerKeyService,
                                               com.zemnnni.invest.global.integration.toss.TossInvestClient tossInvestClient) {
        return new StockChartService(stockMasterRepository, objectMapper, brokerKeyService, tossInvestClient);
    }

    @Bean
    public StockDetailService stockDetailService(StockMasterRepository stockMasterRepository,
                                                 ObjectMapper objectMapper) {
        return new StockDetailService(stockMasterRepository, objectMapper);
    }

    /* ── 기존 빈 ── */

    @Bean
    public Client meiliSearchClient(@Value("${meilisearch.url}") String url,
                                    @Value("${meilisearch.key}") String key) {
        return new Client(new Config(url, key));
    }

    @Bean
    public StockMasterSyncService stockMasterSyncService(StockMasterRepository stockMasterRepository,
                                                         JdbcTemplate jdbcTemplate,
                                                         Client meiliSearchClient,
                                                         ObjectMapper objectMapper) {
        return new StockMasterSyncService(stockMasterRepository, jdbcTemplate, meiliSearchClient, objectMapper);
    }

    @Bean
    public ApplicationRunner stockMasterInitRunner(StockMasterSyncService stockMasterSyncService) {
        return args -> stockMasterSyncService.initOnStartup();
    }

    @Bean
    public OrderService orderService(UserBrokerKeyRepository userBrokerKeyRepository,
                                     BrokerClientFactory brokerClientFactory,
                                     EncryptionUtil encryptionUtil,
                                     @Value("${invest.trading.enabled:false}") boolean tradingEnabled) {
        return new OrderService(userBrokerKeyRepository, brokerClientFactory, encryptionUtil, tradingEnabled);
    }

    /* ── 알림 / 모닝 브리핑 빈 ── */

    @Bean
    public NotificationSettingService notificationSettingService(NotificationSettingRepository notificationSettingRepository,
                                                                   WatchStockRepository watchStockRepository,
                                                                   UserKakaoAuthRepository userKakaoAuthRepository) {
        return new NotificationSettingService(notificationSettingRepository, watchStockRepository, userKakaoAuthRepository);
    }

    @Bean
    public KakaoNotificationService kakaoNotificationService(
            UserKakaoAuthRepository userKakaoAuthRepository,
            EncryptionUtil encryptionUtil,
            ObjectMapper objectMapper,
            @Value("${invest.kakao.app-key:}") String kakaoAppKey,
            @Value("${invest.kakao.app-secret:}") String kakaoAppSecret) {
        return new KakaoNotificationService(
                userKakaoAuthRepository, encryptionUtil, objectMapper,
                kakaoAppKey, kakaoAppSecret);
    }

    @Bean
    public MorningBriefService morningBriefService(DashboardService dashboardService,
                                                    StockDetailService stockDetailService) {
        return new MorningBriefService(dashboardService, stockDetailService);
    }

    @Bean
    public MorningBriefScheduler morningBriefScheduler(NotificationSettingService notificationSettingService,
                                                        MorningBriefService morningBriefService,
                                                        EmailNotificationService emailNotificationService,
                                                        KakaoNotificationService kakaoNotificationService) {
        return new MorningBriefScheduler(notificationSettingService, morningBriefService,
                emailNotificationService, kakaoNotificationService);
    }
}
