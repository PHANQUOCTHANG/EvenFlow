/*
   Licensed to the Apache Software Foundation (ASF) under one or more
   contributor license agreements.  See the NOTICE file distributed with
   this work for additional information regarding copyright ownership.
   The ASF licenses this file to You under the Apache License, Version 2.0
   (the "License"); you may not use this file except in compliance with
   the License.  You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/
var showControllersOnly = false;
var seriesFilter = "";
var filtersOnlySampleSeries = true;

/*
 * Add header in statistics table to group metrics by category
 * format
 *
 */
function summaryTableHeader(header) {
    var newRow = header.insertRow(-1);
    newRow.className = "tablesorter-no-sort";
    var cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Requests";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 3;
    cell.innerHTML = "Executions";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 7;
    cell.innerHTML = "Response Times (ms)";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Throughput";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 2;
    cell.innerHTML = "Network (KB/sec)";
    newRow.appendChild(cell);
}

/*
 * Populates the table identified by id parameter with the specified data and
 * format
 *
 */
function createTable(table, info, formatter, defaultSorts, seriesIndex, headerCreator) {
    var tableRef = table[0];

    // Create header and populate it with data.titles array
    var header = tableRef.createTHead();

    // Call callback is available
    if(headerCreator) {
        headerCreator(header);
    }

    var newRow = header.insertRow(-1);
    for (var index = 0; index < info.titles.length; index++) {
        var cell = document.createElement('th');
        cell.innerHTML = info.titles[index];
        newRow.appendChild(cell);
    }

    var tBody;

    // Create overall body if defined
    if(info.overall){
        tBody = document.createElement('tbody');
        tBody.className = "tablesorter-no-sort";
        tableRef.appendChild(tBody);
        var newRow = tBody.insertRow(-1);
        var data = info.overall.data;
        for(var index=0;index < data.length; index++){
            var cell = newRow.insertCell(-1);
            cell.innerHTML = formatter ? formatter(index, data[index]): data[index];
        }
    }

    // Create regular body
    tBody = document.createElement('tbody');
    tableRef.appendChild(tBody);

    var regexp;
    if(seriesFilter) {
        regexp = new RegExp(seriesFilter, 'i');
    }
    // Populate body with data.items array
    for(var index=0; index < info.items.length; index++){
        var item = info.items[index];
        if((!regexp || filtersOnlySampleSeries && !info.supportsControllersDiscrimination || regexp.test(item.data[seriesIndex]))
                &&
                (!showControllersOnly || !info.supportsControllersDiscrimination || item.isController)){
            if(item.data.length > 0) {
                var newRow = tBody.insertRow(-1);
                for(var col=0; col < item.data.length; col++){
                    var cell = newRow.insertCell(-1);
                    cell.innerHTML = formatter ? formatter(col, item.data[col]) : item.data[col];
                }
            }
        }
    }

    // Add support of columns sort
    table.tablesorter({sortList : defaultSorts});
}

$(document).ready(function() {

    // Customize table sorter default options
    $.extend( $.tablesorter.defaults, {
        theme: 'blue',
        cssInfoBlock: "tablesorter-no-sort",
        widthFixed: true,
        widgets: ['zebra']
    });

    var data = {"OkPercent": 100.0, "KoPercent": 0.0};
    var dataset = [
        {
            "label" : "FAIL",
            "data" : data.KoPercent,
            "color" : "#FF6347"
        },
        {
            "label" : "PASS",
            "data" : data.OkPercent,
            "color" : "#9ACD32"
        }];
    $.plot($("#flot-requests-summary"), dataset, {
        series : {
            pie : {
                show : true,
                radius : 1,
                label : {
                    show : true,
                    radius : 3 / 4,
                    formatter : function(label, series) {
                        return '<div style="font-size:8pt;text-align:center;padding:2px;color:white;">'
                            + label
                            + '<br/>'
                            + Math.round10(series.percent, -2)
                            + '%</div>';
                    },
                    background : {
                        opacity : 0.5,
                        color : '#000'
                    }
                }
            }
        },
        legend : {
            show : true
        }
    });

    // Creates APDEX table
    createTable($("#apdexTable"), {"supportsControllersDiscrimination": true, "overall": {"data": [0.9974554707379135, 500, 1500, "Total"], "isController": false}, "titles": ["Apdex", "T (Toleration threshold)", "F (Frustration threshold)", "Label"], "items": [{"data": [1.0, 500, 1500, "0.2 setup: gateway healthz"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue join (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask (quota_exceeded 200 - expected per-user limit)"], "isController": false}, {"data": [1.0, 500, 1500, "3.1 hold"], "isController": false}, {"data": [1.0, 500, 1500, "3.4 payment create"], "isController": false}, {"data": [1.0, 500, 1500, "4.2 AI result poll"], "isController": false}, {"data": [1.0, 500, 1500, "5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0"], "isController": false}, {"data": [1.0, 500, 1500, "2.1 queue join (waiter)"], "isController": false}, {"data": [0.0, 500, 1500, "0.1 setup: guard target + JWT fixture self-test"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue status (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "3.2 hold replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "3.6 sandbox webhook"], "isController": false}, {"data": [1.0, 500, 1500, "3.7 order (await ISSUED)"], "isController": false}, {"data": [1.0, 500, 1500, "3.8 checkout verdict: ISSUED"], "isController": false}, {"data": [1.0, 500, 1500, "3.3 order (amount)"], "isController": false}, {"data": [1.0, 500, 1500, "3.5 payment replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "2.2 queue status (poll)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask"], "isController": false}, {"data": [1.0, 500, 1500, "1.1 queue join (spike)"], "isController": false}, {"data": [1.0, 500, 1500, "0.3 setup: availability (ticket type)"], "isController": false}]}, function(index, item){
        switch(index){
            case 0:
                item = item.toFixed(3);
                break;
            case 1:
            case 2:
                item = formatDuration(item);
                break;
        }
        return item;
    }, [[0, 0]], 3);

    // Create statistics table
    createTable($("#statisticsTable"), {"supportsControllersDiscrimination": true, "overall": {"data": ["Total", 393, 0, 0.0, 10.674300254452922, 0, 1759, 4.0, 11.0, 13.0, 35.06, 5.701353527440483, 2.420899160029595, 5.397352742234989], "isController": false}, "titles": ["Label", "#Samples", "FAIL", "Error %", "Average", "Min", "Max", "Median", "90th pct", "95th pct", "99th pct", "Transactions/s", "Received", "Sent"], "items": [{"data": ["0.2 setup: gateway healthz", 1, 0, 0.0, 56.0, 56, 56, 56.0, 56.0, 56.0, 56.0, 17.857142857142858, 2.964564732142857, 4.429408482142857], "isController": false}, {"data": ["3.0 queue join (buyer)", 5, 0, 0.0, 13.4, 7, 35, 8.0, 35.0, 35.0, 35.0, 1.3947001394700138, 0.8992002266387726, 1.370728730822873], "isController": false}, {"data": ["4.1 AI ask (quota_exceeded 200 - expected per-user limit)", 10, 0, 0.0, 4.3, 4, 5, 4.0, 5.0, 5.0, 5.0, 1.8338529249954152, 4.616868008435723, 1.4608142880066017], "isController": false}, {"data": ["3.1 hold", 5, 0, 0.0, 21.8, 17, 36, 18.0, 36.0, 36.0, 36.0, 1.6313213703099512, 0.634048735725938, 1.981481953507341], "isController": false}, {"data": ["3.4 payment create", 5, 0, 0.0, 13.2, 11, 16, 13.0, 16.0, 16.0, 16.0, 1.6857720836142953, 1.1441519512811866, 1.7670974165542817], "isController": false}, {"data": ["4.2 AI result poll", 50, 0, 0.0, 4.68, 4, 6, 5.0, 6.0, 6.0, 6.0, 2.4453465055998436, 1.0343529154643714, 1.749951093069888], "isController": false}, {"data": ["5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0", 1, 0, 0.0, 30.0, 30, 30, 30.0, 30.0, 30.0, 30.0, 33.333333333333336, 1.9205729166666667, 0.0], "isController": false}, {"data": ["2.1 queue join (waiter)", 10, 0, 0.0, 10.799999999999999, 7, 35, 8.0, 32.50000000000001, 35.0, 35.0, 2.455795677799607, 1.5828370579567779, 2.44188589759332], "isController": false}, {"data": ["0.1 setup: guard target + JWT fixture self-test", 1, 0, 0.0, 1759.0, 1759, 1759, 1759.0, 1759.0, 1759.0, 1759.0, 0.5685048322910744, 0.0, 0.0], "isController": false}, {"data": ["3.0 queue status (buyer)", 5, 0, 0.0, 3.6, 3, 4, 4.0, 4.0, 4.0, 4.0, 1.6350555918901242, 0.6786119399934598, 1.751297825376063], "isController": false}, {"data": ["3.2 hold replay (same Idempotency-Key)", 5, 0, 0.0, 7.2, 5, 10, 7.0, 10.0, 10.0, 10.0, 1.6523463317911435, 0.6857882724719102, 2.007019890118969], "isController": false}, {"data": ["3.6 sandbox webhook", 5, 0, 0.0, 11.8, 9, 13, 13.0, 13.0, 13.0, 13.0, 1.7111567419575633, 0.7185521475017111, 0.8138020833333333], "isController": false}, {"data": ["3.7 order (await ISSUED)", 5, 0, 0.0, 8.0, 5, 12, 7.0, 12.0, 12.0, 12.0, 1.7550017550017551, 1.8197859994734993, 1.235356704106704], "isController": false}, {"data": ["3.8 checkout verdict: ISSUED", 5, 0, 0.0, 5.4, 0, 15, 0.0, 15.0, 15.0, 15.0, 1.7605633802816902, 0.0017193001760563381, 0.0], "isController": false}, {"data": ["3.3 order (amount)", 5, 0, 0.0, 6.0, 5, 8, 6.0, 8.0, 8.0, 8.0, 1.6700066800267201, 1.4478827446559785, 1.1755281396125583], "isController": false}, {"data": ["3.5 payment replay (same Idempotency-Key)", 5, 0, 0.0, 6.2, 5, 8, 6.0, 8.0, 8.0, 8.0, 1.7024174327545114, 1.2003372914538646, 1.7845457737487234], "isController": false}, {"data": ["2.2 queue status (poll)", 199, 0, 0.0, 3.6532663316582914, 3, 8, 4.0, 4.0, 6.0, 8.0, 3.1723258409054678, 0.766429539295393, 3.4390474304559224], "isController": false}, {"data": ["4.1 AI ask", 50, 0, 0.0, 10.459999999999999, 9, 14, 10.0, 12.899999999999999, 13.0, 14.0, 2.4365284342868283, 1.1947079363822426, 1.94389284147946], "isController": false}, {"data": ["1.1 queue join (spike)", 20, 0, 0.0, 11.200000000000001, 8, 34, 9.0, 30.70000000000005, 33.95, 34.0, 4.642525533890436, 2.9922527855153205, 4.612376320218199], "isController": false}, {"data": ["0.3 setup: availability (ticket type)", 1, 0, 0.0, 8.0, 8, 8, 8.0, 8.0, 8.0, 8.0, 125.0, 66.89453125, 37.353515625], "isController": false}]}, function(index, item){
        switch(index){
            // Errors pct
            case 3:
                item = item.toFixed(2) + '%';
                break;
            // Mean
            case 4:
            // Mean
            case 7:
            // Median
            case 8:
            // Percentile 1
            case 9:
            // Percentile 2
            case 10:
            // Percentile 3
            case 11:
            // Throughput
            case 12:
            // Kbytes/s
            case 13:
            // Sent Kbytes/s
                item = item.toFixed(2);
                break;
        }
        return item;
    }, [[0, 0]], 0, summaryTableHeader);

    // Create error table
    createTable($("#errorsTable"), {"supportsControllersDiscrimination": false, "titles": ["Type of error", "Number of errors", "% in errors", "% in all samples"], "items": []}, function(index, item){
        switch(index){
            case 2:
            case 3:
                item = item.toFixed(2) + '%';
                break;
        }
        return item;
    }, [[1, 1]]);

        // Create top5 errors by sampler
    createTable($("#top5ErrorsBySamplerTable"), {"supportsControllersDiscrimination": false, "overall": {"data": ["Total", 393, 0, "", "", "", "", "", "", "", "", "", ""], "isController": false}, "titles": ["Sample", "#Samples", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors"], "items": [{"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}]}, function(index, item){
        return item;
    }, [[0, 0]], 0);

});
