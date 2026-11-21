// Shared page metadata the layout header reads (breadcrumbs). Pages set it
// through <PageHeader breadcrumbs={...}>; when empty the header falls back to
// the active navigation item.
export const pageMeta = $state({ crumbs: [] });
