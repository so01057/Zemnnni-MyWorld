package broker

import "context"

// SetSend puts a Toss made of a function in place of the network, for the tests in broker_test.
func (c *TossClient) SetSend(send func(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error)) {
	c.send = send
}

// WaitRates waits until no ask for a rate is under way. An ask may outlive the request that began it.
func (c *TossClient) WaitRates() {
	for {
		asks, _ := c.rates.others(pairID{})
		if len(asks) == 0 {
			return
		}
		for _, ask := range asks {
			<-ask
		}
	}
}
