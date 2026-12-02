package com.zemnnni.auth.domain.portal.repository;

import com.zemnnni.auth.domain.portal.entity.PortalService;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;
import java.util.Optional;

public interface PortalServiceRepository extends JpaRepository<PortalService, String> {
    List<PortalService> findAllByVisibleYnOrderBySortOrderAscNameAsc(String visibleYn);
    List<PortalService> findAllByOrderBySortOrderAscNameAsc();
    Optional<PortalService> findByServiceKey(String serviceKey);
}
