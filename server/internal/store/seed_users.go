package store

import (
	"log"

	"github.com/csdesk/im-server/internal/auth"
)

// SeedUsers creates default admin/cs accounts when users table is empty.
func SeedUsers(users *UserStore, st Store) error {
	n, err := users.Count()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	type seed struct {
		ID, Username, Password, Name, Role, Skill string
		MaxLoad                                   int
	}
	items := []seed{
		{ID: "admin-001", Username: "admin", Password: "Admin123", Name: "系统管理员", Role: "admin", Skill: "general"},
		{ID: "cs-billing-01", Username: "cs_billing", Password: "Agent123", Name: "小陈·账单", Role: "cs", Skill: "billing", MaxLoad: 5},
		{ID: "cs-product-01", Username: "cs_product", Password: "Agent123", Name: "小周·产品", Role: "cs", Skill: "product", MaxLoad: 5},
		{ID: "cs-tech-01", Username: "cs_tech", Password: "Agent123", Name: "小李·技术", Role: "cs", Skill: "technical", MaxLoad: 5},
		{ID: "cs-general-01", Username: "cs_general", Password: "Agent123", Name: "小王·综合", Role: "cs", Skill: "general", MaxLoad: 8},
		{ID: "user-demo-01", Username: "demo", Password: "Demo123", Name: "演示用户", Role: "user", Skill: "general"},
	}
	for _, item := range items {
		hash, err := auth.HashPassword(item.Password)
		if err != nil {
			return err
		}
		u, err := users.Create(AppUser{
			ID: item.ID, Username: item.Username, PasswordHash: hash,
			DisplayName: item.Name, Role: item.Role, Skill: item.Skill,
			GroupID: item.Skill, Enabled: true,
		})
		if err != nil {
			return err
		}
		if u.Role == "cs" || u.Role == "admin" {
			maxLoad := item.MaxLoad
			if maxLoad <= 0 {
				maxLoad = 5
			}
			if u.Role == "admin" {
				maxLoad = 20
			}
			if err := st.UpsertCSAgent(CSAgent{
				ID: u.ID, Name: u.DisplayName, Skill: u.Skill, GroupID: u.GroupID, MaxLoad: maxLoad,
			}); err != nil {
				return err
			}
		}
		log.Printf("seeded user %s (%s)", item.Username, item.Role)
	}
	return nil
}
