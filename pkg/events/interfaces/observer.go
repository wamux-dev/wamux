package producer_interfaces

import "time"

// Observer receives event dispatch outcomes for metrics. It is optional: nil
// means no instrumentation. Implementations must be cheap and lock-free-ish
// (they run on the event hot path).
type Observer interface {
	// ObserveEvent records one dispatch attempt to a broker. result is "ok" or
	// "error"; d is how long Produce took (not end-to-end delivery for async
	// brokers).
	ObserveEvent(broker, result string, d time.Duration)
	// ObserveEventDelivery records the real outcome of an asynchronous
	// delivery (e.g. a webhook HTTP attempt), as opposed to acceptance into a
	// queue.
	ObserveEventDelivery(broker, result string, d time.Duration)
	// ObserveEventDeadLetter records an event permanently failing delivery.
	ObserveEventDeadLetter(broker, reason string)
}

// ObserverSetter is implemented by producers whose observer is wired after
// construction (the observability registry is built after the producers).
type ObserverSetter interface {
	SetObserver(Observer)
}
