// SPDX-License-Identifier: MIT
pragma solidity ^0.8.13;

import {ERC1155} from "@openzeppelin/contracts/token/ERC1155/ERC1155.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";

/*
type TradeEvent struct {
	BookID      uint64
	TradeID     uint64
	TrdMatchID  uint64
	MakerExecID uint64
	TakerExecID uint64

	Price        int64
	Size         uint64
	MakerUser    uint64
	TakerUser    uint64
	MakerOrderID uint64
	TakerOrderID uint64
}
*/

contract PredictionMarket is ERC1155 {
    enum Outcome {
        Unresolved,
        YES,
        NO
    }

    struct Market {
        uint256 totalVolume;
        address creator;
        uint64 expiryTime;
        Outcome outcome;
        bool resolved;
    }

    struct Trade {
        uint256 marketId;
        uint256 size;
        uint256 price;
        address buyer;
        address seller;
        Outcome outcome;
    }

    address public operator;
    uint256 public constant SZ_DECIMAL = 1e6;
    mapping(uint256 => Market) public markets;
    IERC20 public immutable collateral;
    using SafeERC20 for IERC20;
    uint256 public nextMarketId;

    constructor(address usdc) ERC1155("") {
        require(usdc != address(0), "invalid usdc contract");
        operator = msg.sender;
        collateral = IERC20(usdc);
    }

    function createMarket(uint64 expiryTime) external returns (uint256 marketId) {
        require(msg.sender == operator, "only operator can create market atm");
        require(expiryTime > block.timestamp, "invlaid expiry");

        marketId = nextMarketId++;
        markets[marketId] = Market({
            totalVolume: 0, creator: operator, expiryTime: expiryTime, resolved: false, outcome: Outcome.Unresolved
        });
    }

    function yesTokenId(uint256 marketId) public pure returns (uint256) {
        return marketId * 2;
    }

    function noTokenId(uint256 marketId) public pure returns (uint256) {
        return (marketId * 2) + 1;
    }

    function _mintOutcome(address account, uint256 marketId, Outcome outcome, uint256 amount) internal {
        require(outcome != Outcome.Unresolved, "invalid outcome");

        uint256 tokenId;
        if (outcome == Outcome.YES) {
            tokenId = yesTokenId(marketId);
        } else {
            tokenId = noTokenId(marketId);
        }

        _mint(account, tokenId, amount, "");
    }

    function mintCompleteSet(uint256 marketId, uint256 amount) external {
        Market storage market = markets[marketId];
        require(market.expiryTime != 0, "market does not exist");

        require(amount > 0, "invalid amount");
        require(!market.resolved, "market already resolved");
        require(market.expiryTime > block.timestamp, "cannot mint expired market");

        collateral.safeTransferFrom(msg.sender, address(this), amount);

        _mintOutcome(msg.sender, marketId, Outcome.YES, amount);
        _mintOutcome(msg.sender, marketId, Outcome.NO, amount);
    }

    function burnCompleteSet(uint256 marketId, uint256 amount) external {
        Market storage market = markets[marketId];

        require(market.expiryTime > 0, "market not found");
        require(!market.resolved, "market already resolved");
        require(amount > 0, "invalid amount");

        _burn(msg.sender, yesTokenId(marketId), amount);
        _burn(msg.sender, noTokenId(marketId), amount);

        collateral.safeTransfer(msg.sender, amount);
    }

    function redeem(uint256 marketId, uint256 amount) external {
        Market storage market = markets[marketId];
        require(market.expiryTime > 0, "market not found");
        require(market.resolved, "market not resolved");
        require(amount > 0, "invalid amount");

        uint256 winningTokenId = market.outcome == Outcome.YES ? yesTokenId(marketId) : noTokenId(marketId);
        _burn(msg.sender, winningTokenId, amount);

        collateral.safeTransfer(msg.sender, amount);
    }

    function resolveMarket(uint256 marketId, Outcome outcome) external {
        require(msg.sender == operator, "operator only access");

        Market storage market = markets[marketId];

        require(market.expiryTime > 0, "market not found");
        require(block.timestamp >= market.expiryTime, "market not yet expired");
        require(!market.resolved, "market already resolved");
        require(outcome != Outcome.Unresolved, "invalid outcome");

        market.outcome = outcome;
        market.resolved = true;
    }

    function settleBatch(bytes32 batchId, Trade[] calldata fills, uint256 batchNonce) external {
        require(msg.sender == operator, "operator only access");
        bytes32 expectedbatchId = keccak256(abi.encode(block.chainid, address(this), batchNonce, fills));

        require(batchId == expectedbatchId, "invalid batch");

        for (uint256 i = 0; i < fills.length; i++) {
            Trade calldata f = fills[i];
            Market storage market = markets[f.marketId];
            require(market.expiryTime != 0, "market does not exist");
            require(!market.resolved, "market already resolved");

            market.totalVolume += f.size;
        }

        emit BatchSettled(batchId, fills.length);
    }

    event BatchSettled(bytes32 indexed batchId, uint256 fillsCount);
}
