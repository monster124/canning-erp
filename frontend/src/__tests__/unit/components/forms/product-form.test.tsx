import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NextIntlClientProvider } from "next-intl";
import ruMessages from "@/messages/ru.json";

// Мок API-клиента
jest.mock("@/lib/api/client", () => ({
  apiClient: {
    get: jest.fn(),
    post: jest.fn(),
  },
}));

import { apiClient } from "@/lib/api/client";
import ProductForm from "@/app/[locale]/(dashboard)/masters/products/new/page";

const mockRouter = { push: jest.fn(), back: jest.fn() };
jest.mock("next/navigation", () => ({
  useRouter: () => mockRouter,
  useSearchParams: () => new URLSearchParams(),
}));

function renderForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <NextIntlClientProvider locale="ru" messages={ruMessages}>
      <QueryClientProvider client={qc}>
        <ProductForm />
      </QueryClientProvider>
    </NextIntlClientProvider>,
  );
}

describe("ProductForm", () => {
  beforeEach(() => {
    jest.clearAllMocks();
    (apiClient.get as jest.Mock).mockResolvedValue({ data: [], total: 0, limit: 50, offset: 0 });
  });

  it("validates required fields on empty submit", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByTestId("submit-product"));

    // SKU и name — required
    await waitFor(() => {
      expect(screen.getByTestId("sku-error")).toBeInTheDocument();
    });
    expect(screen.getByText("Поле обязательно для заполнения")).toBeInTheDocument();

    // Сервер не вызывался
    expect(apiClient.post).not.toHaveBeenCalled();
  });

  it("requires shelf_life for finished_good", async () => {
    const user = userEvent.setup();
    renderForm();

    // Заполняем обязательные поля
    await user.type(screen.getByTestId("sku-input"), "FG-001");
    await user.type(screen.getByTestId("name-input"), "Томатная паста");

    // Тип: finished_good (default raw_material → меняем)
    // (Select из shadcn — мокаем через клик; в тесте упрощённо
    //  вызываем onChange через props — см. примечание ниже)
    // Здесь: симулируем выбор через DOM
    const typeTrigger = screen.getByTestId("type-select");
    await user.click(typeTrigger);
    await user.click(screen.getByText("Готовая продукция"));

    await user.click(screen.getByTestId("submit-product"));

    // shelf_life_days обязателен для finished_good
    await waitFor(() => {
      expect(screen.getByTestId("shelf-life-error")).toBeInTheDocument();
    });
    expect(
      screen.getByText("Срок годности обязателен для готовой продукции"),
    ).toBeInTheDocument();
  });

  it("submits and redirects on success", async () => {
    const user = userEvent.setup();
    (apiClient.post as jest.Mock).mockResolvedValueOnce({ id: "prod-123" });

    renderForm();

    await user.type(screen.getByTestId("sku-input"), "RM-001");
    await user.type(screen.getByTestId("name-input"), "Томаты");
    await user.type(screen.getByTestId("shelf-life-input"), "30");
    await user.click(screen.getByTestId("submit-product"));

    await waitFor(() => {
      expect(apiClient.post).toHaveBeenCalledWith(
        "/products",
        expect.objectContaining({ sku: "RM-001", name: "Томаты" }),
      );
    });
    await waitFor(() => {
      expect(mockRouter.push).toHaveBeenCalledWith("/masters/products/prod-123");
    });
  });

  it("shows server error in form field (duplicate SKU)", async () => {
    const user = userEvent.setup();
    (apiClient.post as jest.Mock).mockRejectedValueOnce({
      status: 409,
      apiError: { error: "duplicate sku" },
    });

    renderForm();

    await user.type(screen.getByTestId("sku-input"), "EXISTS-001");
    await user.type(screen.getByTestId("name-input"), "Дубль");
    await user.click(screen.getByTestId("submit-product"));

    // Ошибка 409 → в поле SKU, НЕ в toast
    await waitFor(() => {
      expect(screen.getByTestId("sku-error")).toBeInTheDocument();
    });
    expect(mockRouter.push).not.toHaveBeenCalled();
  });
});