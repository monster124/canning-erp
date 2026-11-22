// src/app/[locale]/(dashboard)/inventory/issues/[id]/fefo-preview/page.tsx
"use client";

import { withAuth } from "@/lib/auth/route-guard";
import { FEFOAllocationView } from "@/components/domain/inventory/fefo-allocation-view";
import { useFEFOPreview } from "@/lib/hooks/api/use-issues";

function FEFOPreviewPage({ params }: { params: { id: string } }) {
  const { data, isLoading } = useFEFOPreview(params.id);

  if (isLoading) return <LoadingSpinner />;
  if (!data) return <NoData />;

  return <FEFOAllocationView result={data} />;
}

export default withAuth(FEFOPreviewPage, {
  requiredPermission: "inventory.read",
});