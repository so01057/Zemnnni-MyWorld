package com.zemnnni.portfolio.global.config;

import com.zemnnni.common.membership.PolicyCache;
import com.zemnnni.portfolio.domain.membership.repository.AccessPolicyRepository;
import com.zemnnni.portfolio.domain.membership.repository.GradeMasterRepository;
import com.zemnnni.portfolio.domain.membership.repository.ServiceMemberRepository;
import com.zemnnni.portfolio.domain.membership.service.AccessPolicyService;
import com.zemnnni.portfolio.domain.membership.service.GradeMasterService;
import com.zemnnni.portfolio.domain.membership.service.ServiceMemberService;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/* 멤버십 관련 서비스 빈 등록 */
@Configuration
public class MembershipConfig {

    @Bean
    public ServiceMemberService serviceMemberService(ServiceMemberRepository serviceMemberRepository) {
        return new ServiceMemberService(serviceMemberRepository);
    }

    @Bean
    public AccessPolicyService accessPolicyService(AccessPolicyRepository accessPolicyRepository, PolicyCache policyCache) {
        return new AccessPolicyService(accessPolicyRepository, policyCache);
    }

    @Bean
    public GradeMasterService gradeMasterService(GradeMasterRepository gradeMasterRepository,
                                                 ServiceMemberRepository serviceMemberRepository,
                                                 AccessPolicyRepository accessPolicyRepository) {
        return new GradeMasterService(gradeMasterRepository, serviceMemberRepository, accessPolicyRepository);
    }
}
