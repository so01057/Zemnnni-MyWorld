package com.zemnnni.plan.domain.comment.repository;

import com.zemnnni.plan.domain.comment.entity.PlanEventComment;
import org.springframework.data.domain.Limit;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface PlanEventCommentRepository extends JpaRepository<PlanEventComment, String> {

    List<PlanEventComment> findAllByEventIdOrderByCreateDtDesc(String eventId, Limit limit);

    void deleteAllByEventId(String eventId);

    void deleteAllByEventIdIn(List<String> eventIds);
}
