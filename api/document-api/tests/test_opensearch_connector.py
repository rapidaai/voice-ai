import unittest
from unittest.mock import AsyncMock, patch

from app.configs.elastic_search_config import ElasticSearchConfig
from app.connectors.elstic_search_connector import ElasticSearchConnector
from app.exceptions.connector_exception import ConnectorClientFailureException


class TestOpenSearchConnector(unittest.IsolatedAsyncioTestCase):
    async def test_connect_uses_async_opensearch_client(self):
        connection = AsyncMock()
        connection.ping.return_value = True
        connector = ElasticSearchConnector(
            ElasticSearchConfig(host="opensearch", port=9200, scheme="http")
        )

        with patch(
            "app.connectors.elstic_search_connector.AsyncOpenSearch",
            return_value=connection,
        ) as client:
            connected = await connector.connect()

        self.assertIs(connected, connection)
        client.assert_called_once_with(hosts=["http://opensearch:9200"])

    async def test_connect_clears_failed_connection(self):
        connection = AsyncMock()
        connection.ping.return_value = False
        connector = ElasticSearchConnector(
            ElasticSearchConfig(host="opensearch", port=9200, scheme="http")
        )

        with patch(
            "app.connectors.elstic_search_connector.AsyncOpenSearch",
            return_value=connection,
        ):
            with self.assertRaises(ConnectorClientFailureException):
                await connector.connect()

        self.assertIsNone(connector.connection)


if __name__ == "__main__":
    unittest.main()
