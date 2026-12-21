# System context

Payments go through @node payment-gateway.

## Diagram

```mermaid
flowchart LR
  shop[Shop] --> gw["@node payment-gateway"]
```

### Links

- [Refund flow](02-flows.md#refunds)
- [Why Stripe](../../adrs/stripe-payments.md)
- [Gateway code](../../../src/payment/gateway.go#L2)
- [Guide](../02-guide.md)
- [Notes folder](../notes)
- [Home](../index.md)
- [External](https://example.com/x.md)

![Rack](../img/rack.svg)

```go
func main() {}
```
