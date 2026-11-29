// Copy into the library's plugins directory and reload plugins.
// Select a Markdown destination under content/articles in an existing site.
export function exportDocument({ title, markdown }) {
  return {
    title,
    markdown,
    assets: {
      contentDir: 'content/articles',
      assetDir: 'static/media',
      urlPrefix: '/media',
      frontmatterFields: ['cover'],
    },
  };
}
