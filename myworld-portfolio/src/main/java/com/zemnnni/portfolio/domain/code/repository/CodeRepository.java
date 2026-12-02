package com.zemnnni.portfolio.domain.code.repository;

import com.zemnnni.portfolio.domain.code.entity.Code;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface CodeRepository extends JpaRepository<Code, String> {

    List<Code> findAllByGroupCodeAndUseYnOrderBySortOrderAsc(String groupCode, String useYn);
}
