# Idempotency

Introduced because of @adr stripe-payments.

## What
Every call that moves money can be retried safely.

## How to apply
Pass an idempotency key derived from the order ID to every payment call.
