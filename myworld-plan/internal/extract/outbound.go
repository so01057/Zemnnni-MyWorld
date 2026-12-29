package extract

import "net/http"

/*
outbound is the client for the Claude API and the transcription service. A call goes to the
address the settings name and nowhere else: a redirect is not followed (its 3xx is an answer like
any other that is not 200), and the proxy variables of the environment are not read.
*/
func outbound() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
