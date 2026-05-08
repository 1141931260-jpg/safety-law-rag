export function displayTitle(title: string): string {
  return title
    .replace(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}_/i, '')
    .replace(/\.(md|txt)$/i, '');
}
