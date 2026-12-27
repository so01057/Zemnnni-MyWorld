package app

import (
	"testing"
	"time"
)

/* The pod's numbers in k8s/28-yuunnmy-backend.yaml: terminationGracePeriodSeconds counts the preStop pause too. */
const (
	itGrace   = 1800 * time.Second
	itPreStop = 10 * time.Second
)

/* TestStopFitsThePodsGrace: every step of a stop at its longest ends before Kubernetes kills the pod, and within a minute when no draft is being written. */
func TestStopFitsThePodsGrace(t *testing.T) {
	p := defaultStop
	if p.drafts != DraftWait {
		t.Fatalf("drafts wait %s, want DraftWait %s", p.drafts, DraftWait)
	}
	if longest := itPreStop + p.http + p.drafts + p.record + p.cleanup; longest >= itGrace {
		t.Fatalf("a stop may take %s, the pod has %s", longest, itGrace)
	}
	if idle := p.http + p.idle + p.cleanup; idle > time.Minute {
		t.Fatalf("a stop with no draft may take %s", idle)
	}
}
