(() => {
  /*__ROUTE__*/
  if (!globalThis.__wxChannelLiteAppRoute?.resolve(location)) {
    globalThis.__wxChannelLiteAppPage?.dispose();
    globalThis.__wxChannelLiteAppSearch?.dispose();
    return { mounted: false };
  }
  /*__PAGE__*/
  /*__SEARCH__*/
  const page = globalThis.__wxChannelLiteAppPage?.tick(/*__ACKS__*/) || { mounted: false };
  return { ...page, search: globalThis.__wxChannelLiteAppSearch?.tick(/*__COMMANDS__*/, /*__CANCELLED__*/) || { ready: false, responses: [] } };
})()
