//go:build integration

package service

// SetIssuanceFailureForTest настраивает искусственный сбой только в integration-сборке.
// В обычной сборке такой точки настройки нет.
func SetIssuanceFailureForTest(service *Decisions, hook func() error) {
	service.failAfterIssuanceInsert = hook
}
