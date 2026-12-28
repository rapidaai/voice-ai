package billing_stripe

import "github.com/stripe/stripe-go/v83"

// Event types recorded by the billing webhook use the Stripe SDK definitions.
const (
	EventCheckoutSessionCompleted     = stripe.EventTypeCheckoutSessionCompleted
	EventCheckoutSessionExpired       = stripe.EventTypeCheckoutSessionExpired
	EventCustomerCreated              = stripe.EventTypeCustomerCreated
	EventCustomerUpdated              = stripe.EventTypeCustomerUpdated
	EventInvoiceFinalized             = stripe.EventTypeInvoiceFinalized
	EventInvoicePaid                  = stripe.EventTypeInvoicePaid
	EventInvoicePaymentFailed         = stripe.EventTypeInvoicePaymentFailed
	EventInvoicePaymentActionRequired = stripe.EventTypeInvoicePaymentActionRequired
	EventInvoiceVoided                = stripe.EventTypeInvoiceVoided
	EventInvoiceMarkedUncollectible   = stripe.EventTypeInvoiceMarkedUncollectible
	EventInvoiceUpdated               = stripe.EventTypeInvoiceUpdated
	EventPaymentMethodUpdated         = stripe.EventTypePaymentMethodUpdated
)
