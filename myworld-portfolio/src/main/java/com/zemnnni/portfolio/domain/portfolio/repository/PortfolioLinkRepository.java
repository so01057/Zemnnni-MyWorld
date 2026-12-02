package com.zemnnni.portfolio.domain.portfolio.repository;

import com.zemnnni.portfolio.domain.portfolio.entity.PortfolioLink;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface PortfolioLinkRepository extends JpaRepository<PortfolioLink, String> {

    List<PortfolioLink> findAllByPortfolioIdOrderBySortOrderAsc(String portfolioId);

    List<PortfolioLink> findAllByPortfolioIdInOrderBySortOrderAsc(List<String> portfolioIds);

    void deleteAllByPortfolioId(String portfolioId);
}
