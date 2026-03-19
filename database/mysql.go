package database

import (
	"database/sql"

	_ "github.com/go-sql-driver/mysql"
)

var MysqlDB *sql.DB

func InitDB() error {
	dataSourceName := "root:root@tcp(127.0.0.1:3306)/netdisk?charset=utf8mb4"
	mysql_DB, err := sql.Open("mysql", dataSourceName)
	if err != nil {
		return err
	}

	mysql_DB.SetMaxOpenConns(20)
	mysql_DB.SetMaxIdleConns(10)
	MysqlDB = mysql_DB
	return MysqlDB.Ping()
}
