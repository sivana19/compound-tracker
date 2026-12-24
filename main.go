package main

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type Unit struct {
	ID           int    `json:"id"`
	Block        string `json:"block" binding:"required"`
	RoomNumber   string `json:"room_number" binding:"required"`
	ResidentName string `json:"resident_name" binding:"required"`
}

type Bill struct {
	ID          int     `json:"id"`
	UnitID      int     `json:"unit_id" binding:"required"`
	Month       string  `json:"month" binding:"required"`
	AmountDue   float64 `json:"amount_due" binding:"required,gt=0"`
	Status      string  `json:"status"`
	TxReference string  `json:"tx_reference,omitempty"`
}

type PayBillRequest struct {
	TxReference string `json:"tx_reference" binding:"required"`
}

type Expense struct {
	ID          int     `json:"id"`
	Category    string  `json:"category" binding:"required,oneof=guards water garbage maintenance"`
	Description string  `json:"description" binding:"required"`
	Amount      float64 `json:"amount" binding:"required,gt=0"`
	Month       string  `json:"month" binding:"required"`
}

type SummaryResponse struct {
	Month            string  `json:"month,omitempty"`
	TotalCollected   float64 `json:"total_collected"`
	TotalSpent       float64 `json:"total_spent"`
	RemainingBalance float64 `json:"remaining_balance"`
}

func main() {
	pool, err := connectDB()
	if err != nil {
		log.Fatalf("database setup failed: %v", err)
	}
	defer pool.Close()
	log.Println("Connected to PostgreSQL")

	r := gin.Default()

	r.GET("/units", func(c *gin.Context) {
		rows, err := pool.Query(
			c.Request.Context(),
			`SELECT id, block, room_number, resident_name FROM units ORDER BY id ASC`,
		)
		if err != nil {
			log.Printf("query units error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch units"})
			return
		}
		defer rows.Close()

		units := []Unit{}
		for rows.Next() {
			var u Unit
			if err := rows.Scan(&u.ID, &u.Block, &u.RoomNumber, &u.ResidentName); err != nil {
				log.Printf("scan unit error: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read unit"})
				return
			}
			units = append(units, u)
		}

		if err := rows.Err(); err != nil {
			log.Printf("iterate units error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "error reading units"})
			return
		}

		c.JSON(http.StatusOK, units)
	})

	r.POST("/units", func(c *gin.Context) {
		var newUnit Unit
		if err := c.ShouldBindJSON(&newUnit); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		newUnit.Block = strings.TrimSpace(newUnit.Block)
		newUnit.RoomNumber = strings.TrimSpace(newUnit.RoomNumber)
		newUnit.ResidentName = strings.TrimSpace(newUnit.ResidentName)
		if newUnit.Block == "" || newUnit.RoomNumber == "" || newUnit.ResidentName == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "block, room_number, and resident_name cannot be blank"})
			return
		}

		err := pool.QueryRow(
			c.Request.Context(),
			`INSERT INTO units (block, room_number, resident_name)
			 VALUES ($1, $2, $3)
			 RETURNING id`,
			newUnit.Block,
			newUnit.RoomNumber,
			newUnit.ResidentName,
		).Scan(&newUnit.ID)
		if err != nil {
			if isDuplicateKey(err) {
				c.JSON(http.StatusConflict, gin.H{"error": "unit with this block and room_number already exists"})
				return
			}
			log.Printf("insert unit error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create unit"})
			return
		}

		c.JSON(http.StatusCreated, newUnit)
	})

	r.GET("/bills", func(c *gin.Context) {
		month := strings.TrimSpace(c.Query("month"))

		rows, err := pool.Query(
			c.Request.Context(),
			`SELECT id, unit_id, month, amount_due, status, COALESCE(tx_reference, '')
			 FROM bills
			 WHERE ($1 = '' OR month = $1)
			 ORDER BY id ASC`,
			month,
		)
		if err != nil {
			log.Printf("query bills error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch bills"})
			return
		}
		defer rows.Close()

		bills := []Bill{}
		for rows.Next() {
			var b Bill
			if err := rows.Scan(&b.ID, &b.UnitID, &b.Month, &b.AmountDue, &b.Status, &b.TxReference); err != nil {
				log.Printf("scan bill error: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read bill"})
				return
			}
			bills = append(bills, b)
		}

		if err := rows.Err(); err != nil {
			log.Printf("iterate bills error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "error reading bills"})
			return
		}

		c.JSON(http.StatusOK, bills)
	})

	r.POST("/bills", func(c *gin.Context) {
		var newBill Bill
		if err := c.ShouldBindJSON(&newBill); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		newBill.Month = strings.TrimSpace(newBill.Month)
		if newBill.Month == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "month cannot be blank"})
			return
		}

		err := pool.QueryRow(
			c.Request.Context(),
			`INSERT INTO bills (unit_id, month, amount_due)
			 VALUES ($1, $2, $3)
			 RETURNING id, status`,
			newBill.UnitID,
			newBill.Month,
			newBill.AmountDue,
		).Scan(&newBill.ID, &newBill.Status)
		if err != nil {
			if isForeignKeyViolation(err) {
				c.JSON(http.StatusNotFound, gin.H{"error": "unit not found"})
				return
			}
			log.Printf("insert bill error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create bill"})
			return
		}

		newBill.TxReference = ""
		c.JSON(http.StatusCreated, newBill)
	})

	r.PATCH("/bills/:id/pay", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid bill id"})
			return
		}

		var req PayBillRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		req.TxReference = strings.TrimSpace(req.TxReference)
		if req.TxReference == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tx_reference cannot be blank"})
			return
		}

		var updated Bill
		err = pool.QueryRow(
			c.Request.Context(),
			`UPDATE bills
			 SET status = 'paid', tx_reference = $1
			 WHERE id = $2 AND status = 'unpaid'
			 RETURNING id, unit_id, month, amount_due, status, tx_reference`,
			req.TxReference,
			id,
		).Scan(
			&updated.ID,
			&updated.UnitID,
			&updated.Month,
			&updated.AmountDue,
			&updated.Status,
			&updated.TxReference,
		)
		if err != nil {
			if isDuplicateKey(err) {
				c.JSON(http.StatusConflict, gin.H{"error": "transaction reference already used"})
				return
			}
			if errors.Is(err, pgx.ErrNoRows) {
				var billExists bool
				checkErr := pool.QueryRow(
					c.Request.Context(),
					`SELECT EXISTS (SELECT 1 FROM bills WHERE id = $1)`,
					id,
				).Scan(&billExists)
				if checkErr != nil {
					log.Printf("check bill exists error: %v", checkErr)
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify bill"})
					return
				}
				if !billExists {
					c.JSON(http.StatusNotFound, gin.H{"error": "bill not found"})
					return
				}
				c.JSON(http.StatusConflict, gin.H{"error": "bill is already paid"})
				return
			}
			log.Printf("pay bill error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to pay bill"})
			return
		}

		c.JSON(http.StatusOK, updated)
	})

	r.GET("/expenses", func(c *gin.Context) {
		month := strings.TrimSpace(c.Query("month"))

		rows, err := pool.Query(
			c.Request.Context(),
			`SELECT id, category, description, amount, month
			 FROM expenses
			 WHERE ($1 = '' OR month = $1)
			 ORDER BY id ASC`,
			month,
		)
		if err != nil {
			log.Printf("query expenses error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch expenses"})
			return
		}
		defer rows.Close()

		expenses := []Expense{}
		for rows.Next() {
			var e Expense
			if err := rows.Scan(&e.ID, &e.Category, &e.Description, &e.Amount, &e.Month); err != nil {
				log.Printf("scan expense error: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read expense"})
				return
			}
			expenses = append(expenses, e)
		}

		if err := rows.Err(); err != nil {
			log.Printf("iterate expenses error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "error reading expenses"})
			return
		}

		c.JSON(http.StatusOK, expenses)
	})

	r.POST("/expenses", func(c *gin.Context) {
		var newExpense Expense
		if err := c.ShouldBindJSON(&newExpense); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		newExpense.Description = strings.TrimSpace(newExpense.Description)
		newExpense.Month = strings.TrimSpace(newExpense.Month)
		if newExpense.Description == "" || newExpense.Month == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "description and month cannot be blank"})
			return
		}

		err := pool.QueryRow(
			c.Request.Context(),
			`INSERT INTO expenses (category, description, amount, month)
			 VALUES ($1, $2, $3, $4)
			 RETURNING id`,
			newExpense.Category,
			newExpense.Description,
			newExpense.Amount,
			newExpense.Month,
		).Scan(&newExpense.ID)
		if err != nil {
			log.Printf("insert expense error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create expense"})
			return
		}

		c.JSON(http.StatusCreated, newExpense)
	})

	r.GET("/summary", func(c *gin.Context) {
		month := strings.TrimSpace(c.Query("month"))

		var totalCollected float64
		err := pool.QueryRow(
			c.Request.Context(),
			`SELECT COALESCE(SUM(amount_due), 0)
			 FROM bills
			 WHERE status = 'paid' AND ($1 = '' OR month = $1)`,
			month,
		).Scan(&totalCollected)
		if err != nil {
			log.Printf("summary collected error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to calculate summary"})
			return
		}

		var totalSpent float64
		err = pool.QueryRow(
			c.Request.Context(),
			`SELECT COALESCE(SUM(amount), 0)
			 FROM expenses
			 WHERE ($1 = '' OR month = $1)`,
			month,
		).Scan(&totalSpent)
		if err != nil {
			log.Printf("summary spent error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to calculate summary"})
			return
		}

		summary := SummaryResponse{
			Month:            month,
			TotalCollected:   totalCollected,
			TotalSpent:       totalSpent,
			RemainingBalance: totalCollected - totalSpent,
		}

		c.JSON(http.StatusOK, summary)
	})

	r.Run(":8080")
}
