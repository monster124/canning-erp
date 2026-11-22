import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NextIntlClientProvider } from "next-intl";
import ruMessages from "@/messages/ru.json";

jest.mock("@/lib/api/client", () => ({
  apiClient: { get: jest.fn(), post: jest.fn() },
}));

import { apiClient } from "@/lib/api/client";
import ReceiptForm from "@/app/[locale]/(dashboard)/inventory/receipts/new/page";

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
        <ReceiptForm />
      </QueryClientProvider>
    </NextIntlClientProvider>,
  );
}

describe("ReceiptForm", () => {
  beforeEach(() => {
    jest.clearAllMocks();
    // Селекты: пустой результат по умолчанию
    (apiClient.get as jest.Mock).mockResolvedValue({ data: [], total: 0, limit: 50, offset: 0 });
  });

  it("validates qty > 0 and lot required", async () => {
    const user = userEvent.setup();
    renderForm();

    // qty = 0 → ошибка positiveNumber
    const qtyInput = screen.getByTestId("line-qty-0");
    await user.clear(qtyInput);
    await user.type(qtyInput, "0");

    // Пустой lot → required
    await user.click(screen.getByTestId("submit-receipt"));

    await waitFor(() => {
      expect(screen.getByText("Стойността трябва да е положителна")).toBeInTheDocument();
    });
    expect(apiClient.post).not.toHaveBeenCalled();
  });

  it("adds and removes dynamic lines", async () => {
    const user = userEvent.setup();
    renderForm();

    // 1 строка изначально
    expect(screen.getByTestId("receipt-line-0")).toBeInTheDocument();
    expect(screen.queryByTestId("receipt-line-1")).not.toBeInTheDocument();

    // Добавляем
    await user.click(screen.getByTestId("add-line"));
    expect(screen.getByTestId("receipt-line-1")).toBeInTheDocument();

    // Удаляем вторую (кнопка удаления видна при > 1 строк)
    await user.click(screen.getByTestId("remove-line-1"));
    expect(screen.queryByTestId("receipt-line-1")).not.toBeInTheDocument();
  });

  it("submits with Idempotency-Key header", async () => {
    const user = userEvent.setup();
    (apiClient.post as jest.Mock).mockResolvedValueOnce({
      id: "doc-1",
      docNumber: "RCV-2024-001",
    });

    renderForm();

    // Заполнение минимальной строки (селекты мокаются пустыми —
    // в реальном тесте мокаем выбор опции)
    await user.type(screen.getByTestId("line-lot-0"), "LOT-001");
    await user.type(screen.getByTestId("line-qty-0"), "100");

    await user.click(screen.getByTestId("submit-receipt"));

    await waitFor(() => {
      expect(apiClient.post).toHaveBeenCalledWith(
        "/inventory/receipts",
        expect.anything(),
        expect.objectContaining({
          headers: expect.objectContaining({
            "Idempotency-Key": expect.any(String),
          }),
        }),
      );
    });
  });
});