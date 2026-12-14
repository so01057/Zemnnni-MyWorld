# Broker parser fixtures

The `*.json` files are broker responses shaped like the Toss, KIS and Kiwoom documentation, with made-up values.

`golden_java.txt` holds what the Java parsers returned for the same files:
- `TossInvestClient`, `KisInvestClient` and `KiwoomInvestClient` private parse methods.
- Called by reflection from a small JDK 21 program on the `myworld-invest` runtime classpath.

`parse_test.go` checks that the Go parsers print the same lines. When a parser changes on purpose, regenerate the golden from the Java classes while they still exist. Do not edit it by hand.
