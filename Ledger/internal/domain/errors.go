package domain

import "errors"

var (
	ErrNegativeAmount = errors.New("Сумма транзакции должна быть больше нуля")
	ErrNullCategory   = errors.New("Категория не должна быть пустой строкой")
	ErrBudget         = errors.New("Превышен бюджет по категории")
	ErrNegativeLimit  = errors.New("Лимит должен быть больше нуля")
	ErrInvalidDate    = errors.New("Некорректная дата транзакции")
	ErrReadJSON       = errors.New("Ошибка чтения JSON")
)
