package dashboard

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

/* slowManual takes a while to price the hand-written holdings */
type slowManual struct{ takes time.Duration }

func (m slowManual) Positions(context.Context, string) ([]ManualPosition, error) {
	time.Sleep(m.takes)
	return nil, nil
}

/* the prices of hand-written holdings (5 seconds at most) are not waited for after the brokers */
func TestSlowBrokerAndSlowPricesAreWaitedForTogether(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := &slowClient{fakeClient: fakeClient{code: "TOSS"}, takes: time.Hour}
		svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss)).WithManual(slowManual{takes: 5 * time.Second})
		start := time.Now()
		res, err := svc.Screen(context.Background(), "u1")
		if took := time.Since(start); err != nil || len(res.FailedBrokers) != 1 || took != onScreen.max {
			t.Fatalf("err %v failed %v after %s", err, res.FailedBrokers, took)
		}
	})
}

func TestLateKeysForgetsWhatIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l lateKeys
		l.mark("k1")
		time.Sleep(lateFor - time.Second)
		l.mark("k2")
		if !l.is("k1") || !l.is("k2") || l.is("k3") {
			t.Fatal("both keys are late")
		}
		time.Sleep(time.Second)
		if l.is("k1") {
			t.Fatal("k1 is over")
		}
		l.mark("k3")
		if len(l.until) != 2 {
			t.Fatalf("kept %d keys, want 2", len(l.until))
		}
		l.clear("k2")
		if l.is("k2") {
			t.Fatal("k2 was cleared")
		}
	})
}
