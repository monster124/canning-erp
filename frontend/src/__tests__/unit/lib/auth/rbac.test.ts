import { useAuthStore } from "@/lib/store/auth-store";

// Тестируем RBAC-логику напрямую через store
describe("RBAC", () => {
  beforeEach(() => {
    useAuthStore.getState().logout();
  });

  it("denies permission when not set", () => {
    const { hasPermission } = useAuthStore.getState();
    expect(hasPermission("inventory.issue")).toBe(false);
  });

  it("grants permission when user has it", () => {
    useAuthStore.getState().setUser({
      id: "user-1",
      email: "test@test.com",
      fullName: "Test User",
      locale: "ru",
      roles: ["storekeeper"],
      permissions: ["inventory.read", "inventory.issue", "inventory.receive"],
    });

    const { hasPermission } = useAuthStore.getState();
    expect(hasPermission("inventory.issue")).toBe(true);
    expect(hasPermission("inventory.read")).toBe(true);
    expect(hasPermission("admin.users.write")).toBe(false);
  });

  it("hasAnyPermission returns true if any matches", () => {
    useAuthStore.getState().setUser({
      id: "user-1",
      email: "test@test.com",
      fullName: "Test User",
      locale: "ru",
      roles: ["viewer"],
      permissions: ["inventory.read"],
    });

    const { hasAnyPermission } = useAuthStore.getState();
    expect(hasAnyPermission(["inventory.read", "inventory.write"])).toBe(true);
    expect(hasAnyPermission(["inventory.write", "admin.users.write"])).toBe(false);
  });

  it("hasRole checks role code", () => {
    useAuthStore.getState().setUser({
      id: "user-1",
      email: "test@test.com",
      fullName: "Test User",
      locale: "ru",
      roles: ["admin", "storekeeper"],
      permissions: [],
    });

    const { hasRole } = useAuthStore.getState();
    expect(hasRole("admin")).toBe(true);
    expect(hasRole("storekeeper")).toBe(true);
    expect(hasRole("director")).toBe(false);
  });
});