package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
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

func main() {
	units := []Unit{
		{ID: 1, Block: "Block A", RoomNumber: "101", ResidentName: "Abebe Kebede"},
	}
	bills := []Bill{}

	r := gin.Default()

	r.GET("/units", func(c *gin.Context) {
		c.JSON(http.StatusOK, units)
	})

	r.POST("/units", func(c *gin.Context) {
		var newUnit Unit
		if err := c.ShouldBindJSON(&newUnit); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		newUnit.ID = len(units) + 1
		units = append(units, newUnit)
		c.JSON(http.StatusCreated, newUnit)
	})

	r.GET("/bills", func(c *gin.Context) {
		c.JSON(http.StatusOK, bills)
	})

	r.POST("/bills", func(c *gin.Context) {
		var newBill Bill
		if err := c.ShouldBindJSON(&newBill); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		unitExists := false
		for _, u := range units {
			if u.ID == newBill.UnitID {
				unitExists = true
				break
			}
		}

		if !unitExists {
			c.JSON(http.StatusNotFound, gin.H{"error": "unit not found"})
			return
		}

		newBill.ID = len(bills) + 1
		newBill.Status = "unpaid"
		bills = append(bills, newBill)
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

		for _, b := range bills {
			if b.TxReference == req.TxReference {
				c.JSON(http.StatusConflict, gin.H{"error": "transaction reference already used"})
				return
			}
		}

		for i := range bills {
			if bills[i].ID == id {
				if bills[i].Status == "paid" {
					c.JSON(http.StatusConflict, gin.H{"error": "bill is already paid"})
					return
				}

				bills[i].Status = "paid"
				bills[i].TxReference = req.TxReference
				c.JSON(http.StatusOK, bills[i])
				return
			}
		}

		c.JSON(http.StatusNotFound, gin.H{"error": "bill not found"})
	})

	r.Run(":8080")
}
