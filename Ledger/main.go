package main

import (
	"Ladger/internal"
	"bufio"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	fmt.Println("“Ledger service started”")

	f, err := os.Open("budgets.json")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	if err := internal.LoadBudgets(bufio.NewReader(f)); err != nil {
		panic(err)
	}
	fmt.Println(internal.ListBudgets())

	internal.SetBudget(internal.NewBudget("Переводы", 2000))
	internal.SetBudget(internal.NewBudget("Транспорт", -5000))

	//fmt.Println("Добавление транзакции не превышающей лимит")
	//tx := internal.NewTransaction(1200, "Переводы", "Какое-то описание", "11.09.2034")
	//err = internal.AddTransaction(tx)
	//if err != nil {
	//	fmt.Println(err)
	//}
	//fmt.Println("Добавление транзакции превышающей лимит")
	//tx = internal.NewTransaction(1000, "Переводы", "Домашние яблоки", "02.09.2034")
	//err = internal.AddTransaction(tx)
	//if err != nil {
	//	fmt.Println(err)
	//}
	//transactions := internal.ListTransactions()
	//for _, tx := range transactions {
	//	fmt.Println(tx)
	//}
	//
	//b := internal.NewBudget("Транспорт", -5000)
	//err = internal.CheckValid(b)
	//if err != nil {
	//	fmt.Println(err)
	//}
	//t := internal.NewTransaction(-10.56, "Покупки", "Описание покупки", "09.10.2026")
	//err = internal.CheckValid(t)
	//if err != nil {
	//	fmt.Println(err)
	//}

	root := http.NewServeMux()
	root.Handle("/api/", http.StripPrefix("/api", internal.NewAPIRouter()))

	srv := &http.Server{
		Addr:         ":8080",
		Handler:      internal.Logging(root), // middleware оборачивает весь роутер
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	log.Println("server started on :8080")
	log.Fatal(srv.ListenAndServe())
}
