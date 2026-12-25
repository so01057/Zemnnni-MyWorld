package broker

import "context"

// SetSend puts a Toss made of a function in place of the network, for the tests in broker_test.
func (c *TossClient) SetSend(send func(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error)) {
	c.send = send
}
