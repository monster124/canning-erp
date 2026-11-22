import { render, screen } from "@testing-library/react";
import { FEFOAllocationView } from "@/components/domain/inventory/fefo-allocation-view";
import type { FEFOResult } from "@/lib/api/types";

const mockResult: FEFOResult = {
  allocations: [
    {
      productId: "p1",
      lotId: "l1",
      lotNumber: "L-001",
      quantity: 50,
      uomId: "u1",
      expiryDate: "2024-12-31",
      wasSplit: false,
      isNearExpiry: false,
    },
    {
      productId: "p1",
      lotId: "l2",
      lotNumber: "L-002",
      quantity: 30,
      uomId: "u1",
      expiryDate: "2024-12-15",
      wasSplit: true,
      isNearExpiry: true,
    },
  ],
  totalAllocated: 80,
  totalAvailable: 120,
  warnings: [
    {
      type: "near_expiry",
      lotId: "l2",
      lotNumber: "L-002",
      message: "Lot L-002 expires in 3 days",
    },
  ],
};

describe("FEFOAllocationView", () => {
  it("renders all allocations", () => {
    render(<FEFOAllocationView result={mockResult} />);

    expect(screen.getByText("L-001")).toBeInTheDocument();
    expect(screen.getByText("L-002")).toBeInTheDocument();
  });

  it("shows total allocated", () => {
    render(<FEFOAllocationView result={mockResult} />);
    expect(screen.getByText("80")).toBeInTheDocument();
  });

  it("shows near-expiry badge for L-002", () => {
    render(<FEFOAllocationView result={mockResult} />);
    expect(screen.getByText("Near")).toBeInTheDocument();
  });

  it("shows split badge for L-002", () => {
    render(<FEFOAllocationView result={mockResult} />);
    expect(screen.getByText("Split")).toBeInTheDocument();
  });

  it("renders warning message", () => {
    render(<FEFOAllocationView result={mockResult} />);
    expect(screen.getByText(/Lot L-002 expires in 3 days/)).toBeInTheDocument();
  });
});