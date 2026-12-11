package ledger

import "errors"

var ErrNegativeAmount = errors.New("Сумма транзакции должна быть больше нуля")

var ErrNullCategory = errors.New("Категория не должна быть пустой строкой")

var ErrBudget = errors.New("Превышен бюджет по категории")

var ErrNegativeLimit = errors.New("Лимит должен быть больше нуля")

var ErrInvalidDate = errors.New("Некорректная дата транзакции")

var ErrReadJSON = errors.New("Ошибка чтения JSON")
